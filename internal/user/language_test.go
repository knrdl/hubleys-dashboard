package user

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hubleys/internal/envconfig"
	"hubleys/internal/userconfig"
)

// TestLanguageMiddleware verifies that the saved language setting overrides
// Accept-Language detection, and that an unset setting keeps the
// header-detected language.
func TestLanguageMiddleware(t *testing.T) {
	newServer := func(t *testing.T) *userconfig.Server {
		t.Helper()
		srv, err := userconfig.NewServer(t.TempDir())
		if err != nil {
			t.Fatalf("userconfig server: %v", err)
		}
		return srv
	}

	capture := func(got *string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := FromContext(r.Context())
			if u == nil {
				*got = "<nil>"
				return
			}
			*got = u.Lang
		})
	}

	request := func(handler http.Handler, acceptLang string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if acceptLang != "" {
			req.Header.Set("Accept-Language", acceptLang)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	t.Run("saved language overrides header", func(t *testing.T) {
		srv := newServer(t)
		lang := "de"
		cfg := *srv.Get("defaultuser")
		cfg.Language = &lang
		if err := srv.Set("defaultuser", &cfg); err != nil {
			t.Fatalf("set: %v", err)
		}

		var got string
		envCfg := &envconfig.Config{SingleUserMode: true}
		handler := Middleware(envCfg, LanguageMiddleware(srv, capture(&got)))
		request(handler, "fr-FR,fr;q=0.9")
		if got != "de" {
			t.Errorf("lang = %q, want saved %q (overrides Accept-Language fr)", got, "de")
		}
	})

	t.Run("unset language keeps header detection", func(t *testing.T) {
		srv := newServer(t) // default config: Language nil

		var got string
		envCfg := &envconfig.Config{SingleUserMode: true}
		handler := Middleware(envCfg, LanguageMiddleware(srv, capture(&got)))
		request(handler, "fr-FR,fr;q=0.9")
		if got != "fr" {
			t.Errorf("lang = %q, want header-detected fr (region subtag stripped)", got)
		}
	})

	t.Run("no user in context passes through", func(t *testing.T) {
		srv := newServer(t)
		var got string
		// LanguageMiddleware without Middleware: no user in context.
		handler := LanguageMiddleware(srv, capture(&got))
		request(handler, "de")
		if got != "<nil>" {
			t.Errorf("lang = %q, want <nil> (no user in context)", got)
		}
	})
}
