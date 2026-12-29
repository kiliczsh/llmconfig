// Package launchd manages per-user macOS LaunchAgents that keep models running.
package launchd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const labelPrefix = "com.github.kiliczsh.llmconfig."

// Agent describes one LaunchAgent.
type Agent struct {
	Name    string // model name
	Args    []string
	Env     map[string]string
	LogFile string
}

// Label returns the launchd label for a model.
func Label(name string) string { return labelPrefix + name }

func agentsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("launchd: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents"), nil
}

func plistPath(name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("launchd: %q cannot be used as a service name", name)
	}
	dir, err := agentsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, Label(name)+".plist"), nil
}

// Plist renders the agent's property list. The model starts at login and is
// restarted when it exits with an error, but not after a normal stop.
func (a Agent) Plist() []byte {
	var b bytes.Buffer
	text := func(tag, s string) {
		b.WriteString("<" + tag + ">")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</" + tag + ">\n")
	}
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	text("key", "Label")
	text("string", Label(a.Name))
	text("key", "ProgramArguments")
	b.WriteString("<array>\n")
	for _, arg := range a.Args {
		text("string", arg)
	}
	b.WriteString("</array>\n")
	text("key", "EnvironmentVariables")
	b.WriteString("<dict>\n")
	keys := make([]string, 0, len(a.Env))
	for k := range a.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		text("key", k)
		text("string", a.Env[k])
	}
	b.WriteString("</dict>\n")
	text("key", "RunAtLoad")
	b.WriteString("<true/>\n")
	text("key", "KeepAlive")
	b.WriteString("<dict>\n<key>SuccessfulExit</key>\n<false/>\n</dict>\n")
	text("key", "ThrottleInterval")
	b.WriteString("<integer>30</integer>\n")
	// llmconfig allows the backend 10 seconds to stop before killing it.
	text("key", "ExitTimeOut")
	b.WriteString("<integer>20</integer>\n")
	// The default, "Standard", lets macOS slow down CPU and I/O.
	text("key", "ProcessType")
	text("string", "Interactive")
	text("key", "StandardOutPath")
	text("string", a.LogFile)
	text("key", "StandardErrorPath")
	text("string", a.LogFile)
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

// Install writes the agent and starts it, replacing an earlier version.
func Install(a Agent) (string, error) {
	path, err := plistPath(a.Name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", fmt.Errorf("launchd: %w", err)
	}
	if err := unload(a.Name); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, a.Plist(), 0644); err != nil {
		return "", fmt.Errorf("launchd: %w", err)
	}
	if err := launchctl("bootstrap", domain(), path); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// Uninstall stops the agent and removes it.
func Uninstall(name string) error {
	path, err := plistPath(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no service is installed for %q", name)
	}
	if err := unload(name); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("launchd: %w", err)
	}
	return nil
}

// List returns the names of the models that have an agent.
func List() ([]string, error) {
	dir, err := agentsDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("launchd: %w", err)
	}
	var names []string
	for _, e := range entries {
		if name, ok := strings.CutPrefix(e.Name(), labelPrefix); ok {
			if name, ok := strings.CutSuffix(name, ".plist"); ok {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

// Installed reports whether the model has an agent.
func Installed(name string) bool {
	path, err := plistPath(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// Loaded reports whether launchd currently knows the agent.
func Loaded(name string) bool {
	return exec.Command("launchctl", "print", domain()+"/"+Label(name)).Run() == nil
}

// unload removes the agent from launchd and waits until it is gone, because
// bootout returns before a slow process has exited.
func unload(name string) error {
	if !Loaded(name) {
		return nil
	}
	bootoutErr := launchctl("bootout", domain()+"/"+Label(name))
	for deadline := time.Now().Add(25 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if !Loaded(name) {
			return nil
		}
	}
	return errors.Join(fmt.Errorf("launchd: %s did not stop in time", name), bootoutErr)
}

func domain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func launchctl(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
