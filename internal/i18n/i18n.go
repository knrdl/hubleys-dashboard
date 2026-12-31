package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
)

//go:embed locales
var localesFS embed.FS

// Translator holds all translations loaded from embedded JSON files.
// Structure: map[locale][fullKey] → translated string.
// Full key format: "domain.nested.key" (e.g. "settings.nav.background").
// Nested JSON objects are flattened with dot separators at load time.
type Translator struct {
	translations map[string]map[string]string
}

// Load reads all locales/*/*.json from the embedded FS and builds the
// translation map. Panics on invalid JSON — fail fast at startup.
func Load() *Translator {
	tr := &Translator{
		translations: make(map[string]map[string]string),
	}

	locales, err := fs.ReadDir(localesFS, "locales")
	if err != nil {
		panic("i18n: cannot read locales dir: " + err.Error())
	}

	for _, locale := range locales {
		if !locale.IsDir() {
			continue
		}
		lang := locale.Name()
		tr.translations[lang] = make(map[string]string)

		files, err := fs.ReadDir(localesFS, "locales/"+lang)
		if err != nil {
			panic(fmt.Sprintf("i18n: cannot read locales/%s: %v", lang, err))
		}

		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			domain := strings.TrimSuffix(f.Name(), ".json")
			data, err := fs.ReadFile(localesFS, "locales/"+lang+"/"+f.Name())
			if err != nil {
				panic(fmt.Sprintf("i18n: cannot read %s/%s: %v", lang, f.Name(), err))
			}

			var raw map[string]any
			if err := json.Unmarshal(data, &raw); err != nil {
				panic(fmt.Sprintf("i18n: invalid JSON in %s/%s: %v", lang, f.Name(), err))
			}
			flatten(raw, domain, tr.translations[lang])
		}
	}

	return tr
}

// flatten recursively walks nested JSON objects and stores leaf string
// values with dot-separated keys. E.g. {"a":{"b":"c"}} with prefix "x"
// produces key "x.a.b" → "c".
func flatten(obj map[string]any, prefix string, out map[string]string) {
	for k, v := range obj {
		key := prefix + "." + k
		switch val := v.(type) {
		case string:
			out[key] = val
		case map[string]any:
			flatten(val, key, out)
		}
	}
}

// T returns the translation for the given key in the given language.
// Key format: "domain.nested.key" (e.g. "common.settings", "settings.nav.background").
// Fallback chain: requested locale → English → the key itself (with warning logged).
func (tr *Translator) T(lang, key string) string {
	if v, ok := tr.translations[lang][key]; ok {
		return v
	}
	if v, ok := tr.translations["en"][key]; ok {
		return v
	}
	slog.Warn("missing translation", "lang", lang, "key", key)
	return key
}

// Locales returns the sorted list of available locale codes.
func (tr *Translator) Locales() []string {
	return slices.Sorted(maps.Keys(tr.translations))
}
