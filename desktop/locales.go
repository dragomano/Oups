package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type LocaleInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type dictionary = map[string]any

func decodeLocale(data []byte) dictionary {
	var dict dictionary
	if json.Unmarshal(data, &dict) != nil {
		return nil
	}
	return dict
}

func embeddedEnglish() dictionary {
	data, _ := assets.ReadFile("locales/en.json")
	return decodeLocale(data)
}

func readLocale(path string) dictionary {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	dict := decodeLocale(data)
	if dict == nil || translate(dict, "meta.code") != strings.TrimSuffix(filepath.Base(path), ".json") {
		return nil
	}
	return dict
}

func (p paths) listLocales() []LocaleInfo {
	seen := make(map[string]LocaleInfo)
	for _, dir := range p.localeDirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, file := range files {
			code, ok := strings.CutSuffix(file.Name(), ".json")
			if !ok || file.IsDir() || !validLocaleCode(code) {
				continue
			}
			if _, exists := seen[code]; exists {
				continue
			}
			dict := readLocale(filepath.Join(dir, file.Name()))
			if name := translate(dict, "meta.name"); name != "" {
				seen[code] = LocaleInfo{code, name}
			}
		}
	}
	if len(seen) == 0 {
		dict := embeddedEnglish()
		return []LocaleInfo{{translate(dict, "meta.code"), translate(dict, "meta.name")}}
	}
	out := make([]LocaleInfo, 0, len(seen))
	for _, code := range slices.Sorted(maps.Keys(seen)) {
		out = append(out, seen[code])
	}
	return out
}

func validLocaleCode(code string) bool {
	return code != "" && strings.IndexFunc(code, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_')
	}) < 0
}

func (p paths) externalLocale(code string) dictionary {
	if validLocaleCode(code) {
		for _, dir := range p.localeDirs {
			if dict := readLocale(filepath.Join(dir, code+".json")); dict != nil {
				return dict
			}
		}
	}
	return nil
}

func mergeLocale(base, override dictionary) {
	for key, value := range override {
		if nested, ok := value.(map[string]any); ok && key != "meta" {
			if prior, ok := base[key].(map[string]any); ok {
				mergeLocale(prior, nested)
				continue
			}
		}
		base[key] = value
	}
}

func (p paths) locale(code string) dictionary {
	base := embeddedEnglish()
	mergeLocale(base, p.externalLocale("en"))
	if code != "en" {
		mergeLocale(base, p.externalLocale(code))
	}
	return base
}

func translate(dict dictionary, key string) string {
	var value any = dict
	for _, part := range strings.Split(key, ".") {
		nested, _ := value.(map[string]any)
		value = nested[part]
	}
	text, _ := value.(string)
	return text
}

func matchLocale(preferred string, locales []LocaleInfo) string {
	preferred = strings.ToLower(strings.ReplaceAll(preferred, "_", "-"))
	base, _, _ := strings.Cut(preferred, "-")
	for _, locale := range locales {
		if strings.EqualFold(strings.ReplaceAll(locale.Code, "_", "-"), preferred) {
			return locale.Code
		}
	}
	for _, locale := range locales {
		candidate, _, _ := strings.Cut(strings.ReplaceAll(locale.Code, "_", "-"), "-")
		if strings.EqualFold(candidate, base) {
			return locale.Code
		}
	}
	for _, locale := range locales {
		if locale.Code == "en" {
			return locale.Code
		}
	}
	return locales[0].Code
}
