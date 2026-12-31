package user

import (
	"context"
	"net/http"

	"hubleys/internal/userconfig"
)

// LanguageMiddleware overrides user.Info.Lang with the user's saved
// language setting, falling back to Accept-Language detection when unset.
// Wire it after Middleware (see AGENTS.md).
func LanguageMiddleware(userCfgSrv *userconfig.Server, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := FromContext(r.Context())
		if u != nil {
			if cfg := userCfgSrv.Get(u.UserID); cfg.Language != nil && *cfg.Language != "" {
				updated := *u
				updated.Lang = *cfg.Language
				ctx := context.WithValue(r.Context(), userContextKey, &updated)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}
