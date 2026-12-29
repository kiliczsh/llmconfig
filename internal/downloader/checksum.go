package downloader

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// VerifyChecksum compares a file with an expected "sha256:<hex>" value.
func VerifyChecksum(path, expected string) error {
	// expected format: "sha256:<hex>"
	parts := strings.SplitN(expected, ":", 2)
	if len(parts) != 2 || parts[0] != "sha256" {
		return fmt.Errorf("checksum: unsupported format %q (expected sha256:<hex>)", expected)
	}
	expectedHex := parts[1]

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("checksum: open: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("checksum: hash: %w", err)
	}

	got := hex.EncodeToString(h.Sum(nil))
	if got != strings.ToLower(expectedHex) {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedHex, got)
	}
	return nil
}

// publishedChecksum returns the SHA-256 that Hugging Face reports for a file, or
// "" when there is none. It is sent with the redirect to the storage host, so
// the earlier responses in the chain have to be searched. Small files carry a
// Git hash in the same header, which is shorter and ignored.
func publishedChecksum(resp *http.Response) string {
	for ; resp != nil; resp = resp.Request.Response {
		etag := strings.Trim(resp.Header.Get("X-Linked-Etag"), `"`)
		if raw, err := hex.DecodeString(etag); err == nil && len(raw) == sha256.Size {
			return "sha256:" + etag
		}
	}
	return ""
}
