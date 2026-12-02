package terminal

import "testing"

func TestFindURLAt(t *testing.T) {
	line := []rune("Veja https://github.com/Geraldoaf/GemTty, por favor.")
	url, s, e := FindURLAt(line, 12)
	want := "https://github.com/Geraldoaf/GemTty"
	if url != want {
		t.Fatalf("FindURLAt() = %q, want %q", url, want)
	}
	if got := string(line[s : e+1]); got != want {
		t.Fatalf("slice = %q, want %q", got, want)
	}

	if u, _, _ := FindURLAt(line, 1); u != "" {
		t.Fatalf("expected empty URL at word, got %q", u)
	}
}
