package envconfig

import (
	"strings"
	"testing"
)

func TestLoad_InvalidUintEnvs(t *testing.T) {
	tests := []struct {
		key  string
		val  string
		want string
	}{
		{"SERVER_REQUEST_FAILFAST_TIMEOUT", "-1", "invalid unsigned integer"},
		{"SERVER_REQUEST_FAILFAST_TIMEOUT", "abc", "invalid unsigned integer"},
		{"SERVER_REQUEST_MAX_TIMEOUT", "1.5", "invalid unsigned integer"},
		{"SERVER_REQUEST_CACHE_TTL", "soon", "invalid unsigned integer"},
		{"BACKGROUND_IMG_MAX_UPLOAD_MB", "10MB", "invalid unsigned integer"},
		{"SERVER_REQUEST_MAX_TIMEOUT", "0", "must be positive"},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.val, func(t *testing.T) {
			t.Setenv(tt.key, tt.val)
			_, err := Load()
			if err == nil {
				t.Fatalf("Load() = no error, want error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err.Error(), tt.want)
			}
		})
	}
}

func TestLoad_AdminsInvalidPrefix(t *testing.T) {
	t.Setenv("ADMINS", "alice,bob")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "invalid admin identifier") {
		t.Errorf("err = %v, want invalid admin identifier error", err)
	}
}

func TestParseAdminsSeparators(t *testing.T) {
	// ADMIN_USERIDS splits on colon too (bare user ids contain no colon),
	// so "d:e" yields two ids
	got, err := parseAdmins("user:a|group:g;user:b", "c,d:e")
	if err != nil {
		t.Fatalf("parseAdmins: %v", err)
	}
	want := []string{"user:a", "group:g", "user:b", "user:c", "user:d", "user:e"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("parseAdmins = %v, want %v", got, want)
	}
}
