package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func ThemesDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gemtty", "themes"), nil
}

func SanitizeThemeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return -1
	}, s)
	return s
}

func SaveCustomTheme(name string, colors ColorOverrides) error {
	clean := SanitizeThemeName(name)
	if clean == "" {
		return errors.New("nome de tema invalido")
	}
	dir, err := ThemesDir()
	if err != nil {
		return err
	}
	return SaveCustomThemeToDir(dir, clean, colors)
}

func SaveCustomThemeToDir(dir, name string, colors ColorOverrides) error {
	clean := SanitizeThemeName(name)
	if clean == "" {
		return errors.New("nome de tema invalido")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(colors, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, clean+".json"), append(data, '\n'), 0o644)
}

func LoadCustomThemes() map[string]ColorOverrides {
	dir, err := ThemesDir()
	if err != nil {
		return nil
	}
	return LoadCustomThemesFromDir(dir)
}

func LoadCustomThemesFromDir(dir string) map[string]ColorOverrides {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	result := make(map[string]ColorOverrides)
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var colors ColorOverrides
		if err := json.Unmarshal(raw, &colors); err != nil {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if clean := SanitizeThemeName(name); clean != "" {
			result[clean] = colors
		}
	}
	return result
}
