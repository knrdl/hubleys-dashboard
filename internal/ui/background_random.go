package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hubleys/internal/envconfig"
	"hubleys/internal/response"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
)

// Dynamic random background image layer (user decision: client-triggered
// pick + localStorage store instead of the old app's server-side bgimg
// cookie — see AGENTS.md deviations). This file holds the GET /background
// endpoint and the image providers; the client side lives in
// js/bg-random.js, the static-mode URL helper in userconfig
// (BackgroundConfig.StaticImageURL).
//
// Old-app sources: src/routes/background/+server.ts, src/lib/server/
// background.ts (generateCurrentBgConfig), src/lib/backgrounds/random.ts.
// Reddit is not ported (Reddit killed unauthenticated .json access in
// 2026 and its RSS feeds).

// randomImageResponse is the GET /background JSON body. ExpiresAt is
// epoch seconds; -1 is the sentinel for "never change" (duration 0) —
// the client must test for -1 BEFORE comparing timestamps (-1 as epoch
// seconds is 1969 and would read as long-expired).
type randomImageResponse struct {
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}

// unsplashAPIBaseURL is a var so tests can point it at a stub server.
var unsplashAPIBaseURL = "https://api.unsplash.com"

// unsplashHTTPClient is shared; the per-request timeout lives on the
// request context (no package-level http.Client.Timeout, which would
// also cover body reads we do not want to bound differently).
var unsplashHTTPClient = &http.Client{}

// BackgroundRandomHandler serves GET /background: it picks a new random
// background image URL for the user's config and returns it as JSON.
// Pick timing, caching and error handling are standing decisions — see
// AGENTS.md.
func BackgroundRandomHandler(userCfgSrv *userconfig.Server, envCfg *envconfig.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}
		bg := userCfgSrv.Get(u.UserID).Background()
		if bg == nil || bg.Background != "random" {
			response.Error(w, http.StatusBadRequest, "random background not configured")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), time.Duration(envCfg.ServerRequestMaxTimeout)*time.Millisecond)
		defer cancel()
		imageURL, err := pickRandomImageURL(ctx, bg, envCfg)
		if err != nil {
			slog.Error("random background image pick failed", "err", err)
			response.Error(w, http.StatusBadGateway, "random background image unavailable")
			return
		}

		expiresAt := int64(-1) // sentinel: never change (duration 0)
		if bg.RandomImage.Duration > 0 {
			expiresAt = time.Now().Unix() + int64(bg.RandomImage.Duration)
		}
		response.JSON(w, http.StatusOK, randomImageResponse{URL: imageURL, ExpiresAt: expiresAt})
	}
}

// pickRandomImageURL resolves one random image URL per the configured
// provider (old app: generateCurrentBgConfig's random branch).
func pickRandomImageURL(ctx context.Context, bg *userconfig.BackgroundConfig, envCfg *envconfig.Config) (string, error) {
	switch bg.RandomImage.Provider {
	case "unsplash":
		if envCfg.UnsplashAPIKey == "" {
			return "", errors.New("unsplash provider requires UNSPLASH_API_KEY")
		}
		return queryUnsplashImageURL(ctx, envCfg, bg.RandomImage.UnsplashQuery)
	case "local":
		return queryLocalImageURL(envCfg.WallpaperDir)
	}
	return "", fmt.Errorf("unknown random image provider: %q", bg.RandomImage.Provider)
}

// queryUnsplashImageURL fetches one random landscape photo URL from the
// unsplash API (old app: queryBgImgUrlUnsplash). Not cached: every pick
// is meant to be fresh — the client-side store provides the stickiness.
func queryUnsplashImageURL(ctx context.Context, envCfg *envconfig.Config, query string) (string, error) {
	search := url.Values{
		"client_id":   {envCfg.UnsplashAPIKey},
		"orientation": {"landscape"},
		"query":       {query},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, unsplashAPIBaseURL+"/photos/random?"+search.Encode(), nil)
	if err != nil {
		return "", fmt.Errorf("building request: %w", err)
	}
	// Old app: console.debug('fetch', input) in src/lib/server/fetch.ts.
	slog.Debug("fetch", "url", req.URL.String())
	res, err := unsplashHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching unsplash: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unsplash returned status %d", res.StatusCode)
	}
	var apiResp struct {
		URLs struct {
			Full string `json:"full"`
		} `json:"urls"`
	}
	if err := json.NewDecoder(res.Body).Decode(&apiResp); err != nil {
		return "", fmt.Errorf("decoding unsplash response: %w", err)
	}
	if apiResp.URLs.Full == "" {
		return "", errors.New("unsplash returned no image URL")
	}
	// Security: only absolute https URLs are accepted. The client applies
	// the URL as a CSS background-image — a relative upstream value would
	// resolve against the app's origin, so it must not reach the client;
	// non-https schemes are rejected to keep provider images on TLS even
	// though img-src now also allows http: for user-configured URLs.
	u, err := url.Parse(apiResp.URLs.Full)
	if err != nil || !u.IsAbs() || u.Host == "" || !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("unsplash returned invalid image URL %q (want absolute https)", apiResp.URLs.Full)
	}
	return apiResp.URLs.Full, nil
}

// queryLocalImageURL picks a random image file under the wallpaper
// directory, recursively, and returns its serving URL
// (old app: queryBgImgUrlLocal). Only image extensions count (same rule
// as hasLocalWallpapers): WallpaperHandler 500s non-image extensions.
// The relative path keeps subdirectories, matching the wildcard route.
func queryLocalImageURL(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !validImageExt(strings.ToLower(filepath.Ext(d.Name()))) {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walking wallpaper dir: %w", err)
	}
	if len(files) == 0 {
		return "", errors.New("no wallpaper files")
	}
	return "/background/wallpaper/" + files[rand.IntN(len(files))], nil
}
