package terminal

import "testing"

func TestScrollbackRingBuffer(t *testing.T) {
	sb := NewScrollback(3)
	sb.Push([]scrollCell{{Char: 'a'}})
	sb.Push([]scrollCell{{Char: 'b'}})
	sb.Push([]scrollCell{{Char: 'c'}})
	sb.Push([]scrollCell{{Char: 'd'}})

	if sb.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", sb.Len())
	}
	if got := sb.Line(0)[0].Char; got != 'b' {
		t.Fatalf("Line(0) = %q, want 'b'", got)
	}
	if got := sb.Line(1)[0].Char; got != 'c' {
		t.Fatalf("Line(1) = %q, want 'c'", got)
	}
	if got := sb.Line(2)[0].Char; got != 'd' {
		t.Fatalf("Line(2) = %q, want 'd'", got)
	}

	sb.Clear()
	if sb.Len() != 0 {
		t.Fatalf("Len() after Clear() = %d, want 0", sb.Len())
	}
}
