package user

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hubleys/internal/envconfig"
)

func testConfig() *envconfig.Config {
	return &envconfig.Config{
		HTTPHeaderUserID:   "Remote-User",
		HTTPHeaderUsername: "Remote-Name",
		HTTPHeaderEmail:    "Remote-Email",
		HTTPHeaderGroups:   "Remote-Groups",
		Admins:             []string{"user:admin", "group:admins"},
	}
}

// --- Extract tests ---

func TestExtract_BasicUser(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "alice")
	r.Header.Set("Remote-Name", "Alice Smith")
	r.Header.Set("Remote-Email", "alice@example.org")
	r.Header.Set("Remote-Groups", "users,editors")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil, expected user")
	}
	if u.UserID != "alice" {
		t.Errorf("UserID = %q, want %q", u.UserID, "alice")
	}
	if u.Username != "Alice Smith" {
		t.Errorf("Username = %q, want %q", u.Username, "Alice Smith")
	}
	if u.Email != "alice@example.org" {
		t.Errorf("Email = %q, want %q", u.Email, "alice@example.org")
	}
	if len(u.Groups) != 2 || u.Groups[0] != "users" || u.Groups[1] != "editors" {
		t.Errorf("Groups = %v, want [users editors]", u.Groups)
	}
	if u.IsAdmin {
		t.Error("IsAdmin = true, want false")
	}
}

func TestExtract_MissingUserID(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)

	u := Extract(r, cfg)
	if u != nil {
		t.Errorf("Extract = %v, want nil for missing userid", u)
	}
}

func TestExtract_EmptyUserID(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "  ")

	u := Extract(r, cfg)
	if u != nil {
		t.Errorf("Extract = %v, want nil for empty userid", u)
	}
}

func TestExtract_AdminByUserID(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "admin")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if !u.IsAdmin {
		t.Error("IsAdmin = false, want true for user:admin")
	}
}

func TestExtract_AdminByGroup(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "bob")
	r.Header.Set("Remote-Groups", "users,admins")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if !u.IsAdmin {
		t.Error("IsAdmin = false, want true for group:admins membership")
	}
}

func TestExtract_NotAdmin(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "charlie")
	r.Header.Set("Remote-Groups", "users")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if u.IsAdmin {
		t.Error("IsAdmin = true, want false")
	}
}

func TestExtract_SingleUserMode(t *testing.T) {
	cfg := testConfig()
	cfg.SingleUserMode = true
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil in single-user mode")
	}
	if u.UserID != "defaultuser" {
		t.Errorf("UserID = %q, want %q", u.UserID, "defaultuser")
	}
	if !u.IsAdmin {
		t.Error("IsAdmin = false, want true in single-user mode")
	}
	if len(u.Groups) != 0 {
		t.Errorf("Groups = %v, want empty", u.Groups)
	}
}

func TestExtract_HeaderInjection(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "alice\nX-Injected: evil")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if u.UserID != "alice" {
		t.Errorf("UserID = %q, want %q (newline injection not sanitized)", u.UserID, "alice")
	}
}

func TestExtract_GroupsVariousSeparators(t *testing.T) {
	cfg := testConfig()
	tests := []struct {
		name   string
		header string
		want   []string
	}{
		{"comma", "a,b,c", []string{"a", "b", "c"}},
		{"semicolon", "a;b;c", []string{"a", "b", "c"}},
		{"colon", "a:b:c", []string{"a", "b", "c"}},
		{"pipe", "a|b|c", []string{"a", "b", "c"}},
		{"mixed", "a,b;c|d:e", []string{"a", "b", "c", "d", "e"}},
		{"whitespace", "  a  ,  b  ,  c  ", []string{"a", "b", "c"}},
		{"empty parts", "a,,b,", []string{"a", "b"}},
		{"empty", "", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			r.Header.Set("Remote-User", "alice")
			r.Header.Set("Remote-Groups", tt.header)

			u := Extract(r, cfg)
			if u == nil {
				t.Fatal("Extract returned nil")
			}
			if len(u.Groups) != len(tt.want) {
				t.Fatalf("Groups = %v, want %v", u.Groups, tt.want)
			}
			for i := range u.Groups {
				if u.Groups[i] != tt.want[i] {
					t.Errorf("Groups[%d] = %q, want %q", i, u.Groups[i], tt.want[i])
				}
			}
		})
	}
}

func TestExtract_CustomGroupsSeparator(t *testing.T) {
	cfg := testConfig()
	cfg.HTTPHeaderGroupsSep = "+"
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "alice")
	r.Header.Set("Remote-Groups", "group1+group2+group3")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	want := []string{"group1", "group2", "group3"}
	if len(u.Groups) != len(want) {
		t.Fatalf("Groups = %v, want %v", u.Groups, want)
	}
	for i := range u.Groups {
		if u.Groups[i] != want[i] {
			t.Errorf("Groups[%d] = %q, want %q", i, u.Groups[i], want[i])
		}
	}
}

func TestExtract_CustomHeaderNames(t *testing.T) {
	cfg := testConfig()
	cfg.HTTPHeaderUserID = "X-User-ID"
	cfg.HTTPHeaderUsername = "X-User-Name"
	cfg.HTTPHeaderEmail = "X-User-Email"
	cfg.HTTPHeaderGroups = "X-User-Groups"

	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("X-User-ID", "alice")
	r.Header.Set("X-User-Name", "Alice")
	r.Header.Set("X-User-Email", "alice@example.org")
	r.Header.Set("X-User-Groups", "users")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if u.UserID != "alice" {
		t.Errorf("UserID = %q, want %q", u.UserID, "alice")
	}
	if u.Username != "Alice" {
		t.Errorf("Username = %q, want %q", u.Username, "Alice")
	}
}

func TestExtract_LangFromAcceptLanguage(t *testing.T) {
	cfg := testConfig()
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{"missing", "", "en"},
		{"simple", "de", "de"},
		{"with quality", "de-DE,de;q=0.9,en;q=0.8", "de"},
		{"semicolon", "fr; q=1.0", "fr"},
		{"whitespace", "  es  , en", "es"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			r.Header.Set("Remote-User", "alice")
			if tt.header != "" {
				r.Header.Set("Accept-Language", tt.header)
			}

			u := Extract(r, cfg)
			if u == nil {
				t.Fatal("Extract returned nil")
			}
			if u.Lang != tt.want {
				t.Errorf("Lang = %q, want %q", u.Lang, tt.want)
			}
		})
	}
}

func TestExtract_OptionalFieldsEmpty(t *testing.T) {
	cfg := testConfig()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "alice")

	u := Extract(r, cfg)
	if u == nil {
		t.Fatal("Extract returned nil")
	}
	if u.Username != "" {
		t.Errorf("Username = %q, want empty", u.Username)
	}
	if u.Email != "" {
		t.Errorf("Email = %q, want empty", u.Email)
	}
	if len(u.Groups) != 0 {
		t.Errorf("Groups = %v, want empty", u.Groups)
	}
}

// --- Middleware tests ---

func TestMiddleware_StoresUserInContext(t *testing.T) {
	cfg := testConfig()

	var capturedUser *Info
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUser = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	h := Middleware(cfg, next)
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Remote-User", "alice")
	r.Header.Set("Remote-Groups", "users,editors")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, r)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if capturedUser == nil {
		t.Fatal("user not found in context")
	}
	if capturedUser.UserID != "alice" {
		t.Errorf("UserID = %q, want %q", capturedUser.UserID, "alice")
	}
}

func TestMiddleware_Unauthorized(t *testing.T) {
	cfg := testConfig()

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	})

	h := Middleware(cfg, next)
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	// No Remote-User header
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if nextCalled {
		t.Error("next handler was called, should not have been")
	}

	ct := rec.Header().Get("Content-Type")
	if ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/problem+json")
	}

	var body struct {
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body.Status != http.StatusUnauthorized {
		t.Errorf("body status = %d, want %d", body.Status, http.StatusUnauthorized)
	}
	if body.Detail == "" {
		t.Error("response missing 'detail' field")
	}
}

func TestMiddleware_SingleUserMode(t *testing.T) {
	cfg := testConfig()
	cfg.SingleUserMode = true

	var capturedUser *Info
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUser = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	h := Middleware(cfg, next)
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	// No headers at all
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, r)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if capturedUser == nil {
		t.Fatal("user not found in context")
	}
	if capturedUser.UserID != "defaultuser" {
		t.Errorf("UserID = %q, want %q", capturedUser.UserID, "defaultuser")
	}
	if !capturedUser.IsAdmin {
		t.Error("IsAdmin = false, want true")
	}
}

func TestFromContext_Empty(t *testing.T) {
	u := FromContext(context.Background())
	if u != nil {
		t.Errorf("FromContext(empty) = %v, want nil", u)
	}
}

func TestFromContext_WithValue(t *testing.T) {
	want := &Info{UserID: "alice", IsAdmin: true}
	ctx := context.WithValue(context.Background(), userContextKey, want)

	got := FromContext(ctx)
	if got != want {
		t.Errorf("FromContext() = %v, want %v", got, want)
	}
}

// --- Unit tests for helpers ---

func TestSanitizeHeader(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		header string
		want   string
	}{
		{"normal", "alice", "X-User", "alice"},
		{"with whitespace", "  alice  ", "X-User", "alice"},
		{"with newline", "alice\nX-Evil: injected", "X-User", "alice"},
		{"empty header name", "alice", "", ""},
		{"missing header", "", "X-Missing", ""},
		{"only newline", "\n", "X-User", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.value != "" {
				r.Header.Set(tt.header, tt.value)
			}
			got := sanitizeHeader(r, tt.header)
			if got != tt.want {
				t.Errorf("sanitizeHeader(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestIsAdmin(t *testing.T) {
	admins := []string{"user:admin", "group:admins", "group:ops"}
	tests := []struct {
		name   string
		userid string
		groups []string
		want   bool
	}{
		{"admin by userid", "admin", nil, true},
		{"admin by group", "bob", []string{"admins"}, true},
		{"admin by second group", "bob", []string{"users", "ops"}, true},
		{"not admin", "charlie", []string{"users"}, false},
		{"not admin no groups", "charlie", nil, false},
		{"empty admins", "admin", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a []string
			if tt.name != "empty admins" {
				a = admins
			}
			got := isAdmin(tt.userid, tt.groups, a)
			if got != tt.want {
				t.Errorf("isAdmin(%q, %v) = %v, want %v", tt.userid, tt.groups, got, tt.want)
			}
		})
	}
}

func TestDetectLang(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{"missing", "", "en"},
		{"simple", "de", "de"},
		{"with region", "de-DE", "de"},
		{"quality values", "de-DE,de;q=0.9,en-US;q=0.8", "de"},
		{"semicolon", "fr;q=1.0", "fr"},
		{"whitespace", "  es  ,en", "es"},
		{"uppercase tag", "DE-de", "de"},
		{"script subtag", "zh-Hant-TW", "zh"},
		{"no base subtag", "-x", "en"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				r.Header.Set("Accept-Language", tt.header)
			}
			got := detectLang(r)
			if got != tt.want {
				t.Errorf("detectLang(%q) = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}
