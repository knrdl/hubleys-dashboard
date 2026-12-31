package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hubleys/internal/envconfig"
	"hubleys/internal/userconfig"
)

func TestPickRandomImageURLProviderErrors(t *testing.T) {
	envCfg := &envconfig.Config{}
	// unknown provider
	if _, err := pickRandomImageURL(context.Background(), &userconfig.BackgroundConfig{
		RandomImage: userconfig.RandomImageConfig{Provider: "pigeon"},
	}, envCfg); err == nil || !strings.Contains(err.Error(), "unknown random image provider") {
		t.Errorf("err = %v, want unknown provider error", err)
	}
	// unsplash without API key
	if _, err := pickRandomImageURL(context.Background(), &userconfig.BackgroundConfig{
		RandomImage: userconfig.RandomImageConfig{Provider: "unsplash"},
	}, envCfg); err == nil || !strings.Contains(err.Error(), "UNSPLASH_API_KEY") {
		t.Errorf("err = %v, want missing-key error", err)
	}
}

// stubUnsplash points the package-level unsplashAPIBaseURL at srv for the
// duration of the test.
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
		srv.Close() // closed: connections refused
		stubUnsplash(t, srv)
		if _, err := queryUnsplashImageURL(ctx, envCfg, "q"); err == nil || !strings.Contains(err.Error(), "fetching unsplash") {
			t.Errorf("err = %v, want fetching error", err)
		}
	})
	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		t.Cleanup(srv.Close)
		stubUnsplash(t, srv)
		if _, err := queryUnsplashImageURL(ctx, envCfg, "q"); err == nil || !strings.Contains(err.Error(), "status 429") {
			t.Errorf("err = %v, want status error", err)
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not json"))
		}))
		t.Cleanup(srv.Close)
		stubUnsplash(t, srv)
		if _, err := queryUnsplashImageURL(ctx, envCfg, "q"); err == nil || !strings.Contains(err.Error(), "decoding unsplash response") {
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
			if _, err := queryUnsplashImageURL(ctx, envCfg, "q"); err == nil {
				t.Errorf("body %s: want error, got nil", body)
			}
		})
	}
}

func TestQueryLocalImageURLErrors(t *testing.T) {
	// nonexistent dir: the walk fails
	if _, err := queryLocalImageURL(filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "walking wallpaper dir") {
		t.Errorf("err = %v, want walk error", err)
	}
	// dir with only non-image files
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := queryLocalImageURL(dir); err == nil || !strings.Contains(err.Error(), "no wallpaper files") {
		t.Errorf("err = %v, want no wallpaper files", err)
	}
	// dir with an image in a subdirectory: URL keeps the relative path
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
