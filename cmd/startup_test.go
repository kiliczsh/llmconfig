package cmd

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/runner"
	"github.com/kiliczsh/llmconfig/internal/state"
)

func TestWaitForStartedServerStopsChildOnCanceledStartup(t *testing.T) {
	t.Setenv("LLMCONFIG_CONFIG_DIR", t.TempDir())
	store := state.NewStore()
	child := exec.Command(os.Args[0], "-test.run=^TestStartupChildProcess$")
	child.Env = append(os.Environ(), "LLMCONFIG_TEST_STARTUP_CHILD=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = child.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = child.Process.Kill()
		<-done
	})

	ms := &state.ModelState{Name: "test", PID: child.Process.Pid, Status: "running"}
	if err := store.Put(ms); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := &config.Config{Server: config.ServerSpec{Host: "127.0.0.1", Port: 8080}}
	if err := waitForStartedServer(ctx, store, runner.New(), ms, cfg, nil); err != context.Canceled {
		t.Fatalf("startup error = %v, want %v", err, context.Canceled)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("backend child survived canceled startup")
	}

	saved, err := store.Get(ms.Name)
	if err != nil {
		t.Fatal(err)
	}
	if saved == nil || saved.Status != "error" {
		t.Fatalf("saved state = %+v, want error status", saved)
	}
}

func TestStartupChildProcess(t *testing.T) {
	if os.Getenv("LLMCONFIG_TEST_STARTUP_CHILD") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}

type startupStopRunner struct {
	runner.Runner
	stop func(context.Context, *state.ModelState, time.Duration) error
}

func (r startupStopRunner) Stop(ctx context.Context, ms *state.ModelState, timeout time.Duration) error {
	return r.stop(ctx, ms, timeout)
}

func TestFailedStartupKeepsProcessTrackedWhenStopFails(t *testing.T) {
	t.Setenv("LLMCONFIG_CONFIG_DIR", t.TempDir())
	store := state.NewStore()
	ms := &state.ModelState{Name: "test", PID: 123, Status: "running"}
	if err := store.Put(ms); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stopErr := errors.New("failed to terminate backend")
	r := startupStopRunner{stop: func(ctx context.Context, _ *state.ModelState, _ time.Duration) error {
		if ctx.Err() != nil {
			t.Fatal("shutdown inherited the canceled startup context")
		}
		return stopErr
	}}
	cfg := &config.Config{Server: config.ServerSpec{Host: "127.0.0.1", Port: 8080}}
	err := waitForStartedServer(ctx, store, r, ms, cfg, nil)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, stopErr) {
		t.Fatalf("startup error = %v, want both cancellation and shutdown failure", err)
	}

	saved, err := store.Get(ms.Name)
	if err != nil {
		t.Fatal(err)
	}
	if saved == nil || saved.Status != "running" || saved.PID != ms.PID {
		t.Fatalf("saved state = %+v, want running process %d", saved, ms.PID)
	}
}

func TestWaitHealthyOrExitReportsEarlyExit(t *testing.T) {
	// Another server answers on the port, as in a port conflict.
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer other.Close()
	addr := other.Listener.Addr().(*net.TCPAddr)
	cfg := &config.Config{Server: config.ServerSpec{Host: "127.0.0.1", Port: addr.Port}}
	exited := make(chan error, 1)
	exited <- errors.New("exit status 1")
	err := waitHealthyOrExit(context.Background(), &state.ModelState{Name: "test"}, cfg, exited)
	if err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Fatalf("got %v, want the exit error", err)
	}
}
