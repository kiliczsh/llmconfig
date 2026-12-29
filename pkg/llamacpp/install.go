package llamacpp

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kiliczsh/llmconfig/internal/downloader"
	"github.com/kiliczsh/llmconfig/internal/httpx"
)

func clearQuarantine(path string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("xattr", "-d", "com.apple.quarantine", path).Run()
	}
}

const githubReleasesURL = "https://api.github.com/repos/ggml-org/llama.cpp/releases"

type GithubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []GithubAsset `json:"assets"`
}

type GithubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"` // "sha256:<hex>"; empty on old releases
}

// LatestRelease fetches the latest llama.cpp release metadata from GitHub.
func LatestRelease() (*GithubRelease, error) {
	return latestRelease(githubReleasesURL)
}

func latestRelease(releasesURL string) (*GithubRelease, error) {
	rel, err := fetchRelease(releasesURL + "/latest")
	if err != nil {
		return nil, err
	}
	return resolveBuildRelease(releasesURL, rel)
}

func resolveBuildRelease(releasesURL string, rel *GithubRelease) (*GithubRelease, error) {
	// Stable llama.cpp releases no longer carry platform archives directly.
	// Instead, nightly-tag.txt names the build release containing the binaries
	// produced from the stable tag (for example, v0.4.1 -> b10964).
	for i := range rel.Assets {
		asset := &rel.Assets[i]
		if asset.Name != "nightly-tag.txt" {
			continue
		}

		tag, err := fetchNightlyTag(asset)
		if err != nil {
			return nil, fmt.Errorf("install: resolve stable release %s: %w", rel.TagName, err)
		}
		build, err := releaseByTag(releasesURL, tag)
		if err != nil {
			return nil, fmt.Errorf("install: resolve stable release %s build %s: %w", rel.TagName, tag, err)
		}
		// Keep the stable version in user-facing output while sourcing its
		// platform archives from the associated build release.
		rel.Assets = build.Assets
		return rel, nil
	}

	return rel, nil
}

func fetchRelease(releaseURL string) (*GithubRelease, error) {
	resp, err := httpx.API.Get(releaseURL)
	if err != nil {
		return nil, fmt.Errorf("install: fetch release info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("install: GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel GithubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("install: parse release: %w", err)
	}
	return &rel, nil
}

// ReleaseByTag fetches release metadata for a specific llama.cpp tag from GitHub.
func ReleaseByTag(tag string) (*GithubRelease, error) {
	rel, err := releaseByTag(githubReleasesURL, tag)
	if err != nil {
		return nil, err
	}
	return resolveBuildRelease(githubReleasesURL, rel)
}

func releaseByTag(releasesURL, tag string) (*GithubRelease, error) {
	if strings.ContainsAny(tag, "/\\?#") {
		return nil, fmt.Errorf("install: invalid release tag %q", tag)
	}
	return fetchRelease(releasesURL + "/tags/" + tag)
}

func fetchNightlyTag(asset *GithubAsset) (string, error) {
	resp, err := httpx.API.Get(asset.BrowserDownloadURL)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", asset.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch %s: HTTP %d", asset.Name, resp.StatusCode)
	}

	const maxTagSize = 128
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTagSize+1))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", asset.Name, err)
	}
	if len(body) > maxTagSize {
		return "", fmt.Errorf("%s is too large", asset.Name)
	}

	tag := strings.TrimSpace(string(body))
	if len(tag) < 2 || tag[0] != 'b' {
		return "", fmt.Errorf("invalid tag %q in %s", tag, asset.Name)
	}
	for _, r := range tag[1:] {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("invalid tag %q in %s", tag, asset.Name)
		}
	}
	return tag, nil
}

// PickAsset selects the best release asset for the current OS/arch/backend.
// backend: "cuda", "metal", "cpu", "" (auto-detect)
func PickAsset(rel *GithubRelease, backend string) (*GithubAsset, error) {
	return pickAsset(rel, backend, runtime.GOOS, runtime.GOARCH)
}

func pickAsset(rel *GithubRelease, backend, goos, goarch string) (*GithubAsset, error) {
	// Build preference list
	var patterns []string
	switch goos {
	case "windows":
		switch backend {
		case "cuda":
			patterns = []string{"win-cuda", "windows-cuda"}
		case "cpu":
			patterns = []string{"win-avx2", "win-avx", "windows-avx2", "win-cpu"}
		default:
			// Auto: prefer CUDA, fallback to AVX2
			patterns = []string{"win-cuda", "win-avx2", "win-avx", "windows-avx2", "win-cpu"}
		}
	case "darwin":
		if goarch == "arm64" {
			patterns = []string{"macos-arm64", "osx-arm64"}
		} else {
			patterns = []string{"macos-x64", "osx-x64", "macos-x86_64"}
		}
	case "linux":
		switch backend {
		case "cuda":
			patterns = []string{"linux-cuda", "ubuntu-cuda"}
		case "cpu":
			patterns = []string{"linux-x64", "linux-avx2"}
		default:
			patterns = []string{"linux-cuda", "ubuntu-cuda", "linux-x64", "linux-avx2"}
		}
	}

	lower := func(s string) string { return strings.ToLower(s) }

	for _, pattern := range patterns {
		for i := range rel.Assets {
			a := &rel.Assets[i]
			name := lower(a.Name)
			if strings.HasPrefix(name, "cudart-") {
				continue
			}
			if goos == "windows" && !matchesWindowsArch(name, goarch) {
				continue
			}
			if strings.Contains(name, pattern) && (strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".tar.gz")) {
				return a, nil
			}
		}
	}

	return nil, fmt.Errorf("no suitable asset found for %s/%s (backend: %q)\nAvailable assets:\n%s",
		goos, goarch, backend, listAssets(rel))
}

func matchesWindowsArch(name, goarch string) bool {
	stem := strings.TrimSuffix(strings.TrimSuffix(name, ".tar.gz"), ".zip")
	stem = strings.TrimSuffix(stem, "-kleidiai")
	switch goarch {
	case "amd64":
		// Older Windows x64 releases used AVX names without an architecture suffix.
		return strings.HasSuffix(stem, "-x64") || strings.HasSuffix(stem, "-amd64") ||
			strings.HasSuffix(stem, "-x86_64") || strings.HasSuffix(stem, "-win-avx") ||
			strings.HasSuffix(stem, "-win-avx2") || strings.HasSuffix(stem, "-windows-avx2")
	case "arm64":
		return strings.HasSuffix(stem, "-arm64") || strings.HasSuffix(stem, "-aarch64")
	default:
		return false
	}
}

func listAssets(rel *GithubRelease) string {
	var sb strings.Builder
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, ".zip") || strings.HasSuffix(a.Name, ".tar.gz") {
			fmt.Fprintf(&sb, "  %s\n", a.Name)
		}
	}
	return sb.String()
}

// Install downloads and extracts a release asset into BinDir().
// onProgress is called with (downloaded, total) bytes.
func Install(asset *GithubAsset, onProgress func(downloaded, total int64)) error {
	return InstallTo(asset, BinDir(), onProgress)
}

// InstallTo downloads and extracts a llama.cpp-compatible release asset into
// destDir. Fork integrations use this to share the hardened archive handling
// while keeping their binaries isolated from stock llama.cpp.
func InstallTo(asset *GithubAsset, destDir string, onProgress func(downloaded, total int64)) error {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("install: create bin dir: %w", err)
	}

	// Download to temp file
	tmpFile, err := os.CreateTemp("", "llama-*")
	if err != nil {
		return fmt.Errorf("install: temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	resp, err := httpx.Download.Get(asset.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("install: download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("install: download %s: HTTP %d", asset.Name, resp.StatusCode)
	}

	total := asset.Size
	var downloaded int64
	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := tmpFile.Write(buf[:n]); writeErr != nil {
				return fmt.Errorf("install: write: %w", writeErr)
			}
			downloaded += int64(n)
			if onProgress != nil {
				onProgress(downloaded, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("install: read: %w", readErr)
		}
	}
	tmpFile.Close()
	if asset.Digest != "" {
		if err := downloader.VerifyChecksum(tmpFile.Name(), asset.Digest); err != nil {
			return fmt.Errorf("install: %s: %w", asset.Name, err)
		}
	}

	// Extract
	if strings.HasSuffix(asset.Name, ".zip") {
		return extractZip(tmpFile.Name(), destDir)
	}
	if strings.HasSuffix(asset.Name, ".tar.gz") {
		return extractTarGz(tmpFile.Name(), destDir)
	}
	return fmt.Errorf("install: unsupported archive format: %s", asset.Name)
}

func extractZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("extract: open zip: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		name := filepath.Base(f.Name)
		// Only extract binaries and DLLs we care about
		if !isUsefulFile(name) {
			continue
		}

		destPath := filepath.Join(destDir, name)
		if err := extractZipFile(f, destPath); err != nil {
			return fmt.Errorf("extract: %s: %w", name, err)
		}

		// Make executable on Unix
		if runtime.GOOS != "windows" {
			_ = os.Chmod(destPath, 0755)
			clearQuarantine(destPath)
		}
	}
	return nil
}

func extractTarGz(tarPath, destDir string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return fmt.Errorf("extract: open tar.gz: %w", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("extract: gzip reader: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("extract: read tar: %w", err)
		}
		name := filepath.Base(hdr.Name)
		destPath := filepath.Join(destDir, name)

		switch hdr.Typeflag {
		case tar.TypeSymlink:
			if !isUsefulFile(name) {
				continue
			}
			_ = os.Remove(destPath)
			if err := os.Symlink(filepath.Base(hdr.Linkname), destPath); err != nil {
				return fmt.Errorf("extract: symlink %s: %w", name, err)
			}
		case tar.TypeReg:
			if !isUsefulFile(name) {
				continue
			}
			out, err := os.Create(destPath)
			if err != nil {
				return fmt.Errorf("extract: create %s: %w", name, err)
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return fmt.Errorf("extract: write %s: %w", name, err)
			}
			out.Close()
			if runtime.GOOS != "windows" {
				_ = os.Chmod(destPath, 0755)
				clearQuarantine(destPath)
			}
		}
	}
	return nil
}

// Extract installs llama.cpp from a local archive file (zip or tar.gz).
func Extract(archivePath string) error {
	return ExtractTo(archivePath, BinDir())
}

// ExtractTo installs a local llama.cpp-compatible archive into destDir.
func ExtractTo(archivePath, destDir string) error {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("install: create bin dir: %w", err)
	}
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".zip") {
		return extractZip(archivePath, destDir)
	}
	if strings.HasSuffix(lower, ".tar.gz") {
		return extractTarGz(archivePath, destDir)
	}
	return fmt.Errorf("unsupported archive format: %s", archivePath)
}

func isUsefulFile(name string) bool {
	lower := strings.ToLower(name)
	useful := []string{"llama-server", "llama-cli", "llama-server.exe", "llama-cli.exe"}
	for _, u := range useful {
		if lower == u {
			return true
		}
	}
	// Include DLLs and .so files for backends
	return strings.HasSuffix(lower, ".dll") || strings.HasSuffix(lower, ".so") || strings.HasSuffix(lower, ".dylib")
}

func extractZipFile(f *zip.File, dest string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}
