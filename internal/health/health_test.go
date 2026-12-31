package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHandler_AllHealthy(t *testing.T) {
	dir := t.TempDir()
	logosDir := filepath.Join(dir, "logos")
	usersDir := filepath.Join(dir, "users")
	_ = os.MkdirAll(logosDir, 0755)
	_ = os.MkdirAll(usersDir, 0755)

	h := Handler(logosDir, usersDir)
	req := httptest.NewRequest(http.MethodGet, "/healthcheck", nil)
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestHandler_LogosDirMissing(t *testing.T) {
	dir := t.TempDir()
	usersDir := filepath.Join(dir, "users")
	_ = os.MkdirAll(usersDir, 0755)

	h := Handler(filepath.Join(dir, "nonexistent"), usersDir)
	req := httptest.NewRequest(http.MethodGet, "/healthcheck", nil)
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorContains(t, rec, "logos directory")
}

func TestHandler_LogosPathIsFile(t *testing.T) {
	dir := t.TempDir()
	usersDir := filepath.Join(dir, "users")
	_ = os.MkdirAll(usersDir, 0755)

	logosFile := filepath.Join(dir, "logos")
	_ = os.WriteFile(logosFile, []byte("not a dir"), 0644)

	h := Handler(logosFile, usersDir)
	req := httptest.NewRequest(http.MethodGet, "/healthcheck", nil)
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorContains(t, rec, "logos directory")
}

func TestHandler_UsersDirMissing(t *testing.T) {
	dir := t.TempDir()
	logosDir := filepath.Join(dir, "logos")
	_ = os.MkdirAll(logosDir, 0755)

	h := Handler(logosDir, filepath.Join(dir, "nonexistent"))
	req := httptest.NewRequest(http.MethodGet, "/healthcheck", nil)
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorContains(t, rec, "not writable")
}

func TestHandler_UsersDirNotWritable(t *testing.T) {
	dir := t.TempDir()
	logosDir := filepath.Join(dir, "logos")
	usersDir := filepath.Join(dir, "users")
	_ = os.MkdirAll(logosDir, 0755)
	_ = os.MkdirAll(usersDir, 0755)

	_ = os.Chmod(usersDir, 0555)
	t.Cleanup(func() { _ = os.Chmod(usersDir, 0755) })

	h := Handler(logosDir, usersDir)
	req := httptest.NewRequest(http.MethodGet, "/healthcheck", nil)
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorContains(t, rec, "not writable")
}

func TestIsDir(t *testing.T) {
	dir := t.TempDir()

	if !isDir(dir) {
		t.Error("isDir(existing dir) = false, want true")
	}

	file := filepath.Join(dir, "file.txt")
	_ = os.WriteFile(file, []byte("x"), 0644)
	if isDir(file) {
		t.Error("isDir(existing file) = true, want false")
	}

	if isDir(filepath.Join(dir, "nonexistent")) {
		t.Error("isDir(nonexistent) = true, want false")
	}
}

func TestCanWrite(t *testing.T) {
	dir := t.TempDir()

	if !canWrite(dir) {
		t.Error("canWrite(writable dir) = false, want true")
	}

	roDir := filepath.Join(dir, "readonly")
	_ = os.MkdirAll(roDir, 0555)
	t.Cleanup(func() { _ = os.Chmod(roDir, 0755) })
	if canWrite(roDir) {
		t.Error("canWrite(read-only dir) = true, want false")
	}

	if canWrite(filepath.Join(dir, "nonexistent")) {
		t.Error("canWrite(nonexistent) = true, want false")
	}
}

func TestAvailableSpace(t *testing.T) {
	dir := t.TempDir()

	space, err := availableSpace(dir)
	if err != nil {
		t.Fatalf("availableSpace returned error: %v", err)
	}
	if space == 0 {
		t.Error("availableSpace returned 0 for a real directory")
	}

	_, err = availableSpace(filepath.Join(dir, "nonexistent"))
	if err == nil {
		t.Error("availableSpace(nonexistent) expected error, got nil")
	}
}

func assertErrorContains(t *testing.T, rec *httptest.ResponseRecorder, substr string) {
	t.Helper()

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
		t.Fatalf("failed to decode error response: %v", err)
	}
	if body.Status != rec.Code {
		t.Errorf("body status = %d, want %d", body.Status, rec.Code)
	}
	if !contains(body.Detail, substr) {
		t.Errorf("detail %q does not contain %q", body.Detail, substr)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}())
}
