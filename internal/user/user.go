package user

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"hubleys/internal/envconfig"
	"hubleys/internal/response"
	"hubleys/internal/strutil"
)

// Info holds the authenticated user's identity, extracted from forward-auth
// headers set by the reverse proxy. It is only ever carried in the request
// context and passed to templates — nothing serializes it, so the struct
// deliberately has no JSON tags.
type Info struct {
	UserID   string
	Username string
	Email    string
	Groups   []string
	IsAdmin  bool
	Lang     string
}

type contextKey struct{}

var userContextKey = contextKey{}

// Middleware extracts the user identity from forward-auth headers and stores
// it in the request context. Returns 401 if the userid header is missing
// (unless single-user mode is enabled). Wrap your root handler with this.
func Middleware(cfg *envconfig.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := Extract(r, cfg)
		if u == nil {
			response.Error(w, http.StatusUnauthorized, "forward auth not configured")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// FromContext retrieves the user info stored by Middleware.
// Returns nil if Middleware did not run or extraction failed.
func FromContext(ctx context.Context) *Info {
	u, _ := ctx.Value(userContextKey).(*Info)
	return u
}

// Extract parses the forward-auth headers from the request and returns the
// user's identity. Returns nil if the userid header is missing (unless
// single-user mode is enabled, in which case a default admin user is returned).
func Extract(r *http.Request, cfg *envconfig.Config) *Info {
	if cfg.SingleUserMode {
		return &Info{
			UserID:  "defaultuser",
			Groups:  []string{},
			IsAdmin: true,
			Lang:    detectLang(r),
		}
	}

	userid := sanitizeHeader(r, cfg.HTTPHeaderUserID)
	if userid == "" {
		return nil
	}

	groups := parseGroups(r, cfg)

	return &Info{
		UserID:   userid,
		Username: sanitizeHeader(r, cfg.HTTPHeaderUsername),
		Email:    sanitizeHeader(r, cfg.HTTPHeaderEmail),
		Groups:   groups,
		IsAdmin:  isAdmin(userid, groups, cfg.Admins),
		Lang:     detectLang(r),
	}
}

// sanitizeHeader reads a header value, taking only the first line and trimming
// whitespace. This prevents header injection via embedded newlines.
func sanitizeHeader(r *http.Request, header string) string {
	if header == "" {
		return ""
	}
	val := r.Header.Get(header)
	if idx := strings.IndexByte(val, '\n'); idx >= 0 {
		val = val[:idx]
	}
	return strings.TrimSpace(val)
}

// parseGroups extracts the groups list from the groups header. If a custom
// separator is configured, it's used as a literal string separator. Otherwise,
// groups are split on comma, semicolon, colon, or pipe.
func parseGroups(r *http.Request, cfg *envconfig.Config) []string {
	raw := sanitizeHeader(r, cfg.HTTPHeaderGroups)
	if raw == "" {
		return []string{}
	}

	if cfg.HTTPHeaderGroupsSep != "" {
		parts := strings.Split(raw, cfg.HTTPHeaderGroupsSep)
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				out = append(out, t)
			}
		}
		return out
	}

	return strutil.SplitOn(raw, ',', ';', ':', '|')
}

// isAdmin checks whether the user or any of their groups appears in the
// admins list. Admins entries are "user:x" or "group:y" strings.
func isAdmin(userid string, groups []string, admins []string) bool {
	if slices.Contains(admins, "user:"+userid) {
		return true
	}
	for _, g := range groups {
		if slices.Contains(admins, "group:"+g) {
			return true
		}
	}
	return false
}

// detectLang extracts the preferred language from the Accept-Language header
// (base subtag, lowercased — deliberate deviation documented in AGENTS.md).
// Returns "en" if the header is missing or yields no language subtag.
func detectLang(r *http.Request) string {
	al := r.Header.Get("Accept-Language")
	if al == "" {
		return "en"
	}
	if idx := strings.IndexAny(al, ",;"); idx >= 0 {
		al = al[:idx]
	}
	al = strings.TrimSpace(al)
	if idx := strings.IndexByte(al, '-'); idx >= 0 {
		al = al[:idx]
	}
	al = strings.ToLower(al)
	if al == "" {
		return "en"
	}
	return al
}
