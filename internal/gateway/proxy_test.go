package gateway

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/state"
)

func TestGateway(t *testing.T) {
	t.Setenv("LLMCONFIG_CONFIG_DIR", t.TempDir())
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write([]byte(r.URL.Path + " " + string(body)))
	}))
	defer backend.Close()
	addr := backend.Listener.Addr().(*net.TCPAddr)
	store := state.NewStore()
	for name, status := range map[string]string{"up": "running", "off": "stopped"} {
		if err := store.Put(&state.ModelState{Name: name, Host: "127.0.0.1", Port: addr.Port, Status: status}); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, key, auth, method, path, body string
		status                              int
		want                                string
	}{
		{"routes to the model", "", "", "POST", "/v1/chat/completions", `{"model":"up"}`, 200, `/v1/chat/completions {"model":"up"}`},
		{"stopped model", "", "", "POST", "/v1/chat/completions", `{"model":"off"}`, 503, "not running"},
		{"no model", "", "", "POST", "/v1/chat/completions", `{}`, 400, "model parameter"},
		{"lists running models", "", "", "GET", "/v1/models", "", 200, `"id":"up"`},
		{"key missing", "s3cret", "", "GET", "/v1/models", "", 401, "API key"},
		{"key wrong", "s3cret", "Bearer nope", "POST", "/v1/chat/completions", `{"model":"up"}`, 401, "API key"},
		{"key right", "s3cret", "Bearer s3cret", "GET", "/v1/models", "", 200, `"id":"up"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gw := httptest.NewServer(New(store, tc.key).Handler())
			defer gw.Close()
			req, err := http.NewRequest(tc.method, gw.URL+tc.path, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != tc.status || !strings.Contains(string(body), tc.want) {
				t.Fatalf("got %d %s; want %d %s", resp.StatusCode, body, tc.status, tc.want)
			}
		})
	}
}
