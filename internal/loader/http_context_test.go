package loader

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRequestGetCancellation(t *testing.T) {
	started := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != loaderUserAgent {
			t.Errorf("User-Agent mismatch: got %q want %q", got, loaderUserAgent)
		}
		close(started)
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := requestGet(ctx, s.URL); done <- err }()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("provider request did not cancel")
	}
}

func TestContextBoundFactories(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, name := range GetAvailableLoaders() {
		l, err := GetLoader(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = l.GetSupportedVersions(ctx, LoaderOptions{MCVersion: "1.21"}); err == nil {
			t.Fatalf("%s ignores cancellation", name)
		}
	}
}

func TestDownloadLoaderFileDoesNotLeavePartialOnErrorStatus(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway"))
	}))
	defer s.Close()

	dest := filepath.Join(t.TempDir(), "server.jar")
	err := downloadLoaderFile(context.Background(), s.URL, dest)
	if err == nil {
		t.Fatal("expected error for HTTP 502")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("expected no partial file on disk, got stat err=%v", statErr)
	}
}
