package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"hubleys/internal/envconfig"
	"hubleys/internal/response"
	"hubleys/internal/user"
	"hubleys/internal/userconfig"
)

// Background settings page + uploaded-image serving, ported from the old
// app's src/routes/settings/background/+page.svelte, src/routes/settings/
// utils.ts (saveUserConfig) and src/routes/background/[slug]/+server.ts.
//
// The dynamic random-image layer (GET /background endpoint + providers)
// lives in background_random.go; the client side in js/bg-random.js,
// js/bg-static.js and js/bg-triangles.js (per-mode scripts, user
// decision).

// bgParticleList is the particle radio list: "" (none) first, then the
// nine names in old-app order (src/lib/backgrounds/particles/index.ts).
// The names come from userconfig.ParticlesNames so this list and the
// shell's ParticlesName validation can never drift apart.
var bgParticleList = append([]string{""}, userconfig.ParticlesNames...)

// imageMimeExtensions maps sniffed MIME types to allowed file extensions
// (old app: IMG_MIME_EXTENSIONS in src/lib/backgrounds/mimetype.ts).
var imageMimeExtensions = map[string][]string{
	"image/png":  {".png"},
	"image/jpeg": {".jpg", ".jpeg"},
	"image/webp": {".webp"},
	"image/gif":  {".gif"},
	"image/avif": {".avif"},
}

// BackgroundsDir returns the directory holding uploaded user background
// images (USERS_DIR/backgrounds). Created at startup by main's ensureDirs
// (old app: onServerStartup in hooks.server.ts).
func BackgroundsDir(usersDir string) string {
	return filepath.Join(usersDir, "backgrounds")
}

// backgroundImgPath returns the storage path of an uploaded background
// image (old app: userBackgroundImgFilePath — USERS_DIR/backgrounds/
// basename(imgId); basename keeps crafted slugs inside the directory).
func backgroundImgPath(usersDir, imgID string) string {
	return filepath.Join(BackgroundsDir(usersDir), filepath.Base(imgID))
}

// randomImageID returns a 64-hex-char image id (old app: genRandomId —
// two UUIDs concatenated without dashes).
func randomImageID() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("ui: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// sniffImageMime detects the image MIME type from magic bytes (old app:
// detectImageMimeType — PNG, JPEG, GIF, WebP, AVIF). Returns "" when the
// content is not a recognized image. The file is seeked back to the start.
func sniffImageMime(f multipart.File) (string, error) {
	buf := make([]byte, 512)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", err
	}
	buf = buf[:n]
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	switch {
	case n >= 8 && buf[0] == 0x89 && buf[1] == 0x50 && buf[2] == 0x4e && buf[3] == 0x47 &&
		buf[4] == 0x0d && buf[5] == 0x0a && buf[6] == 0x1a && buf[7] == 0x0a:
		return "image/png", nil
	case n >= 3 && buf[0] == 0xff && buf[1] == 0xd8 && buf[2] == 0xff:
		return "image/jpeg", nil
	case n >= 4 && buf[0] == 0x47 && buf[1] == 0x49 && buf[2] == 0x46 && buf[3] == 0x38:
		return "image/gif", nil
	case n >= 12 && string(buf[0:4]) == "RIFF" && string(buf[8:12]) == "WEBP":
		return "image/webp", nil
	case n >= 12 && string(buf[4:11]) == "ftypavi" && (buf[11] == 'f' || buf[11] == 's'):
		return "image/avif", nil
	}
	return "", nil
}

// imageMimeForExt maps a file extension (lowercased, with dot) to its
// Content-Type and reports whether it is an allowed image extension (old
// app: isExtensionValidImage + mrmime lookup). Callers that only need the
// validity check use validImageExt.
func imageMimeForExt(ext string) (string, bool) {
	for mime, exts := range imageMimeExtensions {
		for _, e := range exts {
			if e == ext {
				return mime, true
			}
		}
	}
	return "", false
}

// validImageExt reports whether ext (lowercased, with dot) is a allowed
// image extension (old app: isExtensionValidImage).
func validImageExt(ext string) bool {
	_, ok := imageMimeForExt(ext)
	return ok
}

// hasLocalWallpapers reports whether the wallpaper directory exists and
// contains at least one image file, recursively (old app: hasLocalBgImgs).
// Only image extensions count (security finding): WallpaperHandler 500s
// non-image extensions when serving.
func hasLocalWallpapers(dir string) bool {
	if dir == "" {
		return false
	}
	found := false
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err // stops the walk; found stays false
		}
		if !d.IsDir() && validImageExt(strings.ToLower(filepath.Ext(d.Name()))) {
			found = true
			return filepath.SkipAll // stop the walk
		}
		return nil
	})
	return found
}

// blurString renders the Blur any-field (false | "dark" | "light") as a
// form value ("dark" | "light" | "false"); anything unexpected falls back
// to "false". The canonical mapping lives in userconfig.BlurModeOf — this
// only translates the "no overlay" "" to the radio's "false" value.
func blurString(blur any) string {
	if mode := userconfig.BlurModeOf(blur); mode != "" {
		return mode
	}
	return "false"
}

// particlesString renders the Particles any-field (false | name) as a
// form value ("" = none); anything unexpected falls back to "".
func particlesString(particles any) string {
	if s, ok := particles.(string); ok {
		for _, name := range bgParticleList[1:] {
			if s == name {
				return s
			}
		}
	}
	return ""
}

// saveBackgroundSettings saves the background page form (old app:
// saveUserConfig in src/routes/settings/utils.ts). Multipart because of
// the optional image upload; enum fields are validated fail-fast (400 on
// crafted requests).
func saveBackgroundSettings(w http.ResponseWriter, r *http.Request, u *user.Info, userCfgSrv *userconfig.Server, envCfg *envconfig.Config) {
	maxMB := envCfg.BackgroundImgMaxUploadMB
	// Always cap the request body (security finding): without a limit,
	// ParseMultipartForm streams an unbounded body to temp files
	// (disk-fill DoS). With uploads disabled the cap is the form-fields
	// budget, so crafted requests fail fast with 413.
	var bodyLimit int64
	if maxMB > 0 {
		bodyLimit = int64(maxMB)<<20 + 1<<20 // upload + slack for form fields
	} else {
		bodyLimit = 1 << 20 // form fields only; uploads are disabled
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			response.Error(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		slog.Error("parsing background form failed", "err", err)
		response.Error(w, http.StatusBadRequest, "invalid multipart form")
		return
	}

	mode := r.Form.Get("background")
	if mode != "triangles" && mode != "static" && mode != "random" {
		response.Error(w, http.StatusBadRequest, "invalid background mode: "+mode)
		return
	}

	// The Backgrounds slice is deep-copied (the shallow struct copy would
	// share it); BackgroundConfig itself is value-only. Background()
	// returns a pointer into the slice, so mutations through bg land in
	// next.
	next := *userCfgSrv.Get(u.UserID)
	next.Backgrounds = append([]userconfig.BackgroundConfig(nil), next.Backgrounds...)
	if next.Background() == nil {
		next.Backgrounds = []userconfig.BackgroundConfig{{}}
	}
	bg := next.Background()
	bg.Background = mode

	switch mode {
	case "static":
		source := r.Form.Get("static-source")
		if source != "upload" && source != "web" {
			response.Error(w, http.StatusBadRequest, "invalid static image source: "+source)
			return
		}
		bg.StaticImage.Source = source
		if source == "web" {
			bg.StaticImage.WebURL = r.Form.Get("web-url")
		}
	case "random":
		provider := r.Form.Get("random-provider")
		if provider != "unsplash" && provider != "local" {
			response.Error(w, http.StatusBadRequest, "invalid random image provider: "+provider)
			return
		}
		// Availability mirrors the settings page gating (user request):
		// the random category is only enabled when at least one provider
		// is usable — unsplash needs UNSPLASH_API_KEY, local needs
		// wallpaper files. Crafted requests outside that fail fast.
		unsplashOK := envCfg.UnsplashAPIKey != ""
		localOK := hasLocalWallpapers(envCfg.WallpaperDir)
		if !unsplashOK && !localOK {
			response.Error(w, http.StatusBadRequest, "random background unavailable: set UNSPLASH_API_KEY or add wallpaper files")
			return
		}
		if provider == "unsplash" && !unsplashOK {
			response.Error(w, http.StatusBadRequest, "unsplash provider requires UNSPLASH_API_KEY")
			return
		}
		if provider == "local" && !localOK {
			response.Error(w, http.StatusBadRequest, "local provider requires files in the wallpaper directory")
			return
		}
		duration, err := strconv.ParseUint(r.Form.Get("duration"), 10, 32)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid duration: "+r.Form.Get("duration"))
			return
		}
		bg.RandomImage.Provider = provider
		bg.RandomImage.UnsplashQuery = r.Form.Get("unsplash-query")
		bg.RandomImage.Duration = uint(duration)
	}

	// Effects and particles apply regardless of mode (old app binds them
	// outside the mode conditionals).
	switch blur := r.Form.Get("blur"); blur {
	case "false":
		bg.Blur = false
	case "dark", "light":
		bg.Blur = blur
	default:
		response.Error(w, http.StatusBadRequest, "invalid blur: "+blur)
		return
	}
	bg.Dots = r.Form.Get("dots") == "on"
	particles := r.Form.Get("particles")
	valid := false
	for _, name := range bgParticleList {
		if particles == name {
			valid = true
			break
		}
	}
	if !valid {
		response.Error(w, http.StatusBadRequest, "invalid particles: "+particles)
		return
	}
	if particles == "" {
		bg.Particles = false
	} else {
		bg.Particles = particles
	}

	// Optional image upload (old app: processed whenever bgImg is
	// present, regardless of mode).
	file, header, err := r.FormFile("bgImg")
	if err == nil {
		defer func() { _ = file.Close() }()
		if !saveBackgroundUpload(w, r, file, header, bg, maxMB, envCfg.UsersDir) {
			return // error response already written
		}
	} else if !errors.Is(err, http.ErrMissingFile) {
		slog.Error("reading background upload failed", "err", err)
		response.Error(w, http.StatusBadRequest, "invalid upload")
		return
	}

	if err := userCfgSrv.Set(u.UserID, &next); err != nil {
		slog.Error("saving settings failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "saving settings failed")
		return
	}
	http.Redirect(w, r, r.PathValue("page")+"?saved=1", http.StatusSeeOther)
}

// saveBackgroundUpload validates and stores one uploaded background image,
// updating bg.StaticImage.UploadURL. Returns false when an error response
// was written (caller must abort the save).
func saveBackgroundUpload(w http.ResponseWriter, r *http.Request, file multipart.File, header *multipart.FileHeader, bg *userconfig.BackgroundConfig, maxMB uint, usersDir string) bool {
	if maxMB == 0 {
		response.Error(w, http.StatusBadRequest, "background image uploads are disabled")
		return false
	}
	if header.Size == 0 {
		response.Error(w, http.StatusBadRequest, "uploaded background image is invalid")
		return false
	}
	if header.Size > int64(maxMB)<<20 {
		response.Error(w, http.StatusRequestEntityTooLarge, "background image must be "+strconv.Itoa(int(maxMB))+"MB or smaller")
		return false
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	mime, err := sniffImageMime(file)
	if err != nil || mime == "" {
		response.Error(w, http.StatusBadRequest, "uploaded background image must be a valid PNG, JPEG, GIF, WebP, or AVIF file")
		return false
	}
	allowed := false
	for _, e := range imageMimeExtensions[mime] {
		if e == ext {
			allowed = true
			break
		}
	}
	if !allowed {
		response.Error(w, http.StatusBadRequest, "uploaded background image must be a valid PNG, JPEG, GIF, WebP, or AVIF file")
		return false
	}

	// Write-then-delete (security finding): the new file is written first
	// and the previous upload removed only after the write succeeded —
	// deleting first would leave the saved config pointing at a deleted
	// file when the write fails. The new id is random, so the two files
	// never collide.
	newID := randomImageID() + ext
	path := backgroundImgPath(usersDir, newID)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		slog.Error("storing background image failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "storing background image failed")
		return false
	}
	out, err := os.Create(path)
	if err != nil {
		slog.Error("storing background image failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "storing background image failed")
		return false
	}
	if _, err := io.Copy(out, file); err != nil {
		_ = out.Close()
		_ = os.Remove(path)
		slog.Error("storing background image failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "storing background image failed")
		return false
	}
	// Close is checked explicitly (not deferred): on a written file it can
	// still report a delayed write error (e.g. flush failure), and an
	// unchecked error here could persist a truncated image.
	if err := out.Close(); err != nil {
		_ = os.Remove(path)
		slog.Error("storing background image failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "storing background image failed")
		return false
	}
	if old := bg.StaticImage.UploadURL; old != "" {
		_ = os.Remove(backgroundImgPath(usersDir, old))
	}
	bg.StaticImage.UploadURL = newID
	return true
}

// uploadCacheControl is the Cache-Control header for uploaded background
// images (user decision): every upload gets a fresh random image ID
// (randomImageID, saveBackgroundUpload), so the content at a given URL
// never changes — the response is immutable and cacheable for a year
// with no revalidation. (An admin replacing files on disk by hand would
// need a hard refresh to see the new content.)
const uploadCacheControl = "max-age=31536000, immutable"

// BackgroundImageHandler serves an uploaded background image
// (GET /background/{slug}), old app: src/routes/background/[slug]/+server.ts.
// The upload stays valid regardless of the currently chosen mode/source
// (user request): the settings page renders its "Show current" link
// whenever an upload exists (BgHasUpload = UploadURL != ""), so gating
// on background=static + source=upload would 403 a link the page
// itself offers. Only a missing backgrounds config 403s (defensive —
// Get normalizes to exactly one entry). The slug is reduced to its
// basename, so crafted paths cannot escape the backgrounds directory.
func BackgroundImageHandler(userCfgSrv *userconfig.Server, envCfg *envconfig.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}
		settings := userCfgSrv.Get(u.UserID)
		if settings.Background() == nil {
			response.Error(w, http.StatusForbidden, "wrong background image provider")
			return
		}
		path := backgroundImgPath(envCfg.UsersDir, r.PathValue("slug"))
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			response.Error(w, http.StatusNotFound, "file not found")
			return
		}
		ext := strings.ToLower(filepath.Ext(path))
		mime, ok := imageMimeForExt(ext)
		if !ok {
			response.Error(w, http.StatusInternalServerError, "invalid image file")
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", uploadCacheControl)
		http.ServeFile(w, r, path)
	}
}

// WallpaperHandler serves wallpaper files
// (GET /background/wallpaper/{wallpaper...}), old app:
// src/routes/background/wallpaper/[...wallpaper]/+server.ts.
// No config gate (user request; see AGENTS.md). Unlike uploads, wallpapers
// may live in subdirectories (the local provider picks recursive relative
// paths), so the wildcard path is joined and containment-checked against
// WallpaperDir instead of basename-reduced: filepath.Join cleans the path,
// and the separator-aware prefix check rejects anything that escapes the
// directory (400) — including sibling directories that share the dir's
// name prefix, which the old app's plain startsWith would have allowed.
// The dir is filepath.Clean'ed before the prefix check: an uncleaned dir
// (e.g. a trailing slash from WALLPAPER_DIR) would never match the joined
// path's prefix and 400 every request (security finding: wallpaper
// trailing-slash bug).
func WallpaperHandler(envCfg *envconfig.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir := envCfg.WallpaperDir
		if dir == "" {
			response.Error(w, http.StatusNotFound, "file not found")
			return
		}
		dir = filepath.Clean(dir)
		full := filepath.Join(dir, filepath.FromSlash(r.PathValue("wallpaper")))
		if full != dir && !strings.HasPrefix(full, dir+string(filepath.Separator)) {
			response.Error(w, http.StatusBadRequest, "invalid wallpaper path")
			return
		}
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			response.Error(w, http.StatusNotFound, "file not found")
			return
		}
		ext := strings.ToLower(filepath.Ext(full))
		mime, ok := imageMimeForExt(ext)
		if !ok {
			response.Error(w, http.StatusInternalServerError, "invalid image file")
			return
		}
		w.Header().Set("Content-Type", mime)
		// Wallpapers can be replaced in place at the same URL (an admin
		// drops a new file over the old one), so they carry the shared
		// SWR policy like logos and the admin favicon; ServeFile supplies
		// the file-mtime Last-Modified and answers conditionals with 304.
		w.Header().Set("Cache-Control", staticCacheControl)
		http.ServeFile(w, r, full)
	}
}
