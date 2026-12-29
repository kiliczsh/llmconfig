package downloader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDownloadVerifiesPublishedChecksum(t *testing.T) {
	const content = "model weights"
	sum := sha256.Sum256([]byte(content))
	good, bad := hex.EncodeToString(sum[:]), strings.Repeat("0", 64)

	for _, tc := range []struct {
		name, etag, configured, partial string
		verify, wantErr                 bool
	}{
		{"matches", good, "", "", true, false},
		{"damaged", bad, "", "", true, true},
		{"verification off", bad, "", "", false, false},
		{"git hash is ignored", strings.Repeat("a", 40), "", "", true, false},
		{"configured value wins", good, "sha256:" + bad, "", true, true},
		{"resumed", good, "", content[:5], true, false},
		{"resumed from a different file", good, "", "XXXXX", true, true},
		{"already complete", good, "", content, true, false},
		{"already complete but damaged", good, "", strings.Repeat("X", len(content)), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Like Hugging Face: the checksum comes with a redirect to storage.
			mux := http.NewServeMux()
			mux.HandleFunc("/resolve", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Linked-Etag", `"`+tc.etag+`"`)
				http.Redirect(w, r, "/storage", http.StatusFound)
			})
			mux.HandleFunc("/storage", func(w http.ResponseWriter, r *http.Request) {
				http.ServeContent(w, r, "m.gguf", time.Time{}, strings.NewReader(content))
			})
			server := httptest.NewServer(mux)
			defer server.Close()

			dir := t.TempDir()
			dest := filepath.Join(dir, "m.gguf")
			if tc.partial != "" {
				if err := os.WriteFile(dest+".tmp", []byte(tc.partial), 0644); err != nil {
					t.Fatal(err)
				}
			}
			_, err := New().Download(context.Background(), &Request{
				URL: server.URL + "/resolve", File: "m.gguf", ModelDir: dir,
				Resume: true, Checksum: tc.configured, VerifyChecksum: tc.verify,
			}, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			data, readErr := os.ReadFile(dest)
			if tc.wantErr {
				if readErr == nil {
					t.Error("a damaged file was kept")
				}
				if _, err := os.Stat(dest + ".tmp"); err == nil {
					t.Error("the damaged partial file was kept, so a retry would fail too")
				}
			} else if string(data) != content {
				t.Errorf("content = %q", data)
			}
		})
	}
}
