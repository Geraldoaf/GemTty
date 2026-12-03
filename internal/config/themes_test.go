package config

import "testing"

func TestCustomThemesSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	err := SaveCustomThemeToDir(dir, "Meu Tema!", ColorOverrides{
		Background: "#101010",
		Accent:     "#F5C542",
	})
	if err != nil {
		t.Fatalf("SaveCustomThemeToDir failed: %v", err)
	}

	loaded := LoadCustomThemesFromDir(dir)
	c, ok := loaded["meu-tema"]
	if !ok {
		t.Fatalf("expected theme 'meu-tema', got %+v", loaded)
	}
	if c.Background != "#101010" || c.Accent != "#F5C542" {
		t.Fatalf("unexpected colors: %+v", c)
	}
}
