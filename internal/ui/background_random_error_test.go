package ui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/httpclient"
	"hubleys/internal/userconfig"
)

func TestPickRandomImageURLProviderErrors(t *testing.T) {
	envCfg := &envconfig.Config{}
	if _, err := pickRandomImageURL(context.Background(), &userconfig.BackgroundConfig{
		RandomImage: userconfig.RandomImageConfig{Provider: "pigeon"},
	}, envCfg, 5*time.Second); err == nil || !strings.Contains(err.Error(), "unknown random image provider") {
		t.Errorf("err = %v, want unknown provider error", err)
	}
	if _, err := pickRandomImageURL(context.Background(), &userconfig.BackgroundConfig{
		RandomImage: userconfig.RandomImageConfig{Provider: "unsplash"},
	}, envCfg, 5*time.Second); err == nil || !strings.Contains(err.Error(), "UNSPLASH_API_KEY") {
		t.Errorf("err = %v, want missing-key error", err)
	}
}

func stubUnsplash(t *testing.T, srv *httptest.Server) {
	t.Helper()
	old := unsplashAPIBaseURL
	unsplashAPIBaseURL = srv.URL
	t.Cleanup(func() { unsplashAPIBaseURL = old })
}

func TestQueryUnsplashImageURLErrors(t *testing.T) {
	envCfg := &envconfig.Config{UnsplashAPIKey: "key"}
	ctx := context.Background()

	t.Run("transport error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		srv.Close()
		stubUnsplash(t, srv)
		_, err := queryUnsplashImageURL(ctx, envCfg, "q", 5*time.Second)
		var fetchErr *httpclient.FetchError
		if !errors.As(err, &fetchErr) {
			t.Errorf("err = %v, want *httpclient.FetchError", err)
		}
	})
	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		t.Cleanup(srv.Close)
		stubUnsplash(t, srv)
		_, err := queryUnsplashImageURL(ctx, envCfg, "q", 5*time.Second)
		var statusErr *httpclient.StatusError
		if !errors.As(err, &statusErr) {
			t.Fatalf("err = %v, want *httpclient.StatusError", err)
		}
		if statusErr.Code != http.StatusTooManyRequests {
			t.Errorf("StatusError.Code = %d, want 429", statusErr.Code)
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not json"))
		}))
		t.Cleanup(srv.Close)
		stubUnsplash(t, srv)
		if _, err := queryUnsplashImageURL(ctx, envCfg, "q", 5*time.Second); err == nil || !strings.Contains(err.Error(), "decoding unsplash response") {
			t.Errorf("err = %v, want decode error", err)
		}
	})
	bodies := map[string]string{
		"empty image URL": `{"urls":{"full":""}}`,
		"non-https URL":   `{"urls":{"full":"http://images.example.com/x.jpg"}}`,
		"relative URL":    `{"urls":{"full":"/photo-1"}}`,
		"hostless URL":    `{"urls":{"full":"https:///photo-1"}}`,
		"unparseable URL": `{"urls":{"full":"https://exa mple.com/x"}}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)
			stubUnsplash(t, srv)
			if _, err := queryUnsplashImageURL(ctx, envCfg, "q", 5*time.Second); err == nil {
				t.Errorf("body %s: want error, got nil", body)
			}
		})
	}
}

func TestQueryLocalImageURLErrors(t *testing.T) {
	if _, err := queryLocalImageURL(filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "walking wallpaper dir") {
		t.Errorf("err = %v, want walk error", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := queryLocalImageURL(dir); err == nil || !strings.Contains(err.Error(), "no wallpaper files") {
		t.Errorf("err = %v, want no wallpaper files", err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "wall.png"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	url, err := queryLocalImageURL(dir)
	if err != nil {
		t.Fatalf("queryLocalImageURL: %v", err)
	}
	if url != "/background/wallpaper/sub/wall.png" {
		t.Errorf("url = %q, want /background/wallpaper/sub/wall.png", url)
	}
}
