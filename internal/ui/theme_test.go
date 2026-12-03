package ui

import (
	"gemtty/internal/config"
	"gemtty/internal/terminal"
	"testing"
)

func TestParseHexColor(t *testing.T) {
	c, ok := ParseHexColor("#F5C542")
	if !ok || c.R != 245 || c.G != 197 || c.B != 66 || c.A != 255 {
		t.Fatalf("ParseHexColor(#F5C542) = (%+v, %v)", c, ok)
	}
	if _, ok := ParseHexColor("invalid"); ok {
		t.Fatalf("expected invalid hex to fail")
	}
}

func TestApplyThemeAndOverrides(t *testing.T) {
	ApplyTheme("dracula", &config.ColorOverrides{
		Background: "#112233",
		Cursor:     "#FF00AA",
	})
	if terminal.DefaultBGColor.R != 0x11 || terminal.DefaultBGColor.G != 0x22 || terminal.DefaultBGColor.B != 0x33 {
		t.Fatalf("unexpected DefaultBGColor: %+v", terminal.DefaultBGColor)
	}
	if terminal.CursorColor.R != 0xFF || terminal.CursorColor.G != 0x00 || terminal.CursorColor.B != 0xAA {
		t.Fatalf("unexpected CursorColor: %+v", terminal.CursorColor)
	}
	ApplyTheme("canario", nil)
}
