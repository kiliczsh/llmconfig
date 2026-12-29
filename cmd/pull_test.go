package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/downloader"
)

type fakeDownloader struct{ err error }

func (f fakeDownloader) Download(_ context.Context, _ *downloader.Request, onProgress func(int64, int64)) (string, error) {
	onProgress(5, 0) // unknown size
	for i := int64(0); i <= 100; i++ {
		onProgress(i*10, 1000)
	}
	return "", f.err
}

func TestRunDownloadPlain(t *testing.T) {
	var out strings.Builder
	if err := runDownloadPlain(context.Background(), fakeDownloader{}, nil, "m.gguf", &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), "%"); got != 10 {
		t.Errorf("printed %d progress lines, want 10:\n%s", got, out.String())
	}
	want := errors.New("offline")
	if err := runDownloadPlain(context.Background(), fakeDownloader{want}, nil, "m.gguf", &out); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}
