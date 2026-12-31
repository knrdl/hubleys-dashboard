package i18n

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tr := Load()
	if tr == nil {
		t.Fatal("Load() returned nil")
	}

	locales := tr.Locales()
	if len(locales) != 5 {
		t.Errorf("expected 5 locales, got %d: %v", len(locales), locales)
	}
}

func TestT(t *testing.T) {
	tr := Load()

	tests := []struct {
		lang string
		key  string
		want string
	}{
		{"en", "common.settings", "Settings"},
		{"de", "common.settings", "Einstellungen"},
		{"en", "weather.feelslike", "feels like"},
		{"de", "weather.feelslike", "gefühlt"},
		{"en", "settings.nav.background", "Background"},
		{"en", "dashboard.search.placeholder", "Search"},
		// Fallback to English for missing locale
		{"fr", "common.settings", "Settings"},
		// Fallback to key for missing translation
		{"en", "nonexistent.key", "nonexistent.key"},
		// Invalid key format
		{"en", "no-dot", "no-dot"},
	}

	for _, tt := range tests {
		got := tr.T(tt.lang, tt.key)
		if got != tt.want {
			t.Errorf("T(%q, %q) = %q, want %q", tt.lang, tt.key, got, tt.want)
		}
	}
}

// TestTranslationsComplete checks that every locale defines a non-empty
// translation for every key in the English base, and no keys beyond it.
// English is the reference: a key missing in another locale would
// silently fall back to English at runtime, and a key missing in English
// would leak the raw key into the UI.
func TestTranslationsComplete(t *testing.T) {
	tr := Load()

	base := tr.translations["en"]
	if len(base) == 0 {
		t.Fatal("english base is empty")
	}
	for key, val := range base {
		if strings.TrimSpace(val) == "" {
			t.Errorf("en: key %q has an empty translation", key)
		}
	}

	for _, lang := range tr.Locales() {
		translations := tr.translations[lang]

		for key, enVal := range base {
			val, ok := translations[key]
			if !ok {
				t.Errorf("%s: missing translation for key %q (en: %q)", lang, key, enVal)
				continue
			}
			if strings.TrimSpace(val) == "" {
				t.Errorf("%s: key %q has an empty translation", lang, key)
			}
			// T() must never fall back to the key itself for a key
			// that exists in the English base.
			if got := tr.T(lang, key); got == key {
				t.Errorf("%s: T(%q) fell back to the key itself", lang, key)
			}
		}

		for key := range translations {
			if _, ok := base[key]; !ok {
				t.Errorf("%s: key %q does not exist in the english base", lang, key)
			}
		}
	}
}
