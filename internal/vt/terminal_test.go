package vt

import (
	"bytes"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
)

func readRow(t *Terminal, y int) string {
	t.Lock()
	defer t.Unlock()
	cols, _ := t.Size()
	var buf bytes.Buffer
	for x := 0; x < cols; x++ {
		c := t.Cell(x, y)
		if c.Attr&AttrWideContinuation != 0 {
			continue
		}
		if c.Char == 0 {
			buf.WriteRune(' ')
		} else {
			buf.WriteRune(c.Char)
		}
	}
	return buf.String()
}

func TestColorDistinction(t *testing.T) {
	if !ColorDefaultFG.IsDefaultFG() || ColorDefaultFG.IsDefaultBG() || ColorDefaultFG.IsIndexed() || ColorDefaultFG.IsRGB() {
		t.Fatalf("unexpected flags for ColorDefaultFG: %#x", ColorDefaultFG)
	}
	if !ColorDefaultBG.IsDefaultBG() || ColorDefaultBG.IsDefaultFG() || ColorDefaultBG.IsIndexed() || ColorDefaultBG.IsRGB() {
		t.Fatalf("unexpected flags for ColorDefaultBG: %#x", ColorDefaultBG)
	}

	idx0 := ColorIndexed(0)
	idx255 := ColorIndexed(255)
	rgb0 := ColorRGB(0, 0, 0)
	rgbBlue := ColorRGB(0, 0, 255)
	rgbFull := ColorRGB(255, 255, 255)

	if idx0 == ColorDefaultFG || idx0 == ColorDefaultBG || idx0 == rgb0 {
		t.Fatalf("ColorIndexed(0) collided with default or RGB(0,0,0)")
	}
	if idx255 == rgbBlue {
		t.Fatalf("ColorIndexed(255) collided with ColorRGB(0,0,255)")
	}
	if !idx0.IsIndexed() || idx0.Index() != 0 || idx0.IsRGB() {
		t.Fatalf("invalid indexed(0): %#x", idx0)
	}
	if !idx255.IsIndexed() || idx255.Index() != 255 {
		t.Fatalf("invalid indexed(255): %#x", idx255)
	}
	if !rgbFull.IsRGB() || rgbFull.IsIndexed() {
		t.Fatalf("invalid rgbFull: %#x", rgbFull)
	}
	r, g, b := ColorRGB(12, 34, 56).RGB()
	if r != 12 || g != 34 || b != 56 {
		t.Fatalf("RGB() = (%d,%d,%d), want (12,34,56)", r, g, b)
	}
	if r, g, b := idx0.RGB(); r != 0 || g != 0 || b != 0 {
		t.Fatalf("non-RGB Color.RGB() = (%d,%d,%d), want (0,0,0)", r, g, b)
	}
	if idx := rgbFull.Index(); idx != 0 {
		t.Fatalf("non-indexed Color.Index() = %d, want 0", idx)
	}
}

func TestSGR(t *testing.T) {
	term := New(40, 5)

	// Basic attributes: bold, dim, italic, underline, blink, reverse, hidden, strikethrough.
	_, _ = term.Write([]byte("\x1b[1;2;3;4;5;7;8;9mA"))
	// Reset individual attributes with 21-29.
	_, _ = term.Write([]byte("\x1b[21mB\x1b[22mC\x1b[23;24;25;27;28;29mD"))
	// 256-color and RGB semicolon forms.
	_, _ = term.Write([]byte("\x1b[38;5;196;48;5;27mE"))
	_, _ = term.Write([]byte("\x1b[0;38;2;10;20;30;48;2;40;50;60mF"))
	// Colon subparameter forms (fish/neovim style), plus 4:3 curly underline and 58 underline color.
	_, _ = term.Write([]byte("\x1b[0;4:3;38:2::11:22:33;48:2::44:55:66;58:2::99:88:77mG"))
	// Indexed colon form and bright ANSI 90-97 / 100-107.
	_, _ = term.Write([]byte("\x1b[0;38:5:202;48:5:17mH"))
	_, _ = term.Write([]byte("\x1b[91;104mI\x1b[39;49mJ"))
	// Dim + bold cleared by 22, dim alone preserved across 21.
	_, _ = term.Write([]byte("\x1b[0;1;2mK\x1b[21mL"))

	term.Lock()
	defer term.Unlock()

	cA := term.Cell(0, 0)
	wantAll := AttrBold | AttrDim | AttrItalic | AttrUnderline | AttrBlink | AttrReverse | AttrHidden | AttrStrikethrough
	if cA.Char != 'A' || cA.Attr != wantAll {
		t.Fatalf("cell A = %+v, want Attr %#x", cA, wantAll)
	}

	cB := term.Cell(1, 0)
	if cB.Attr&AttrBold != 0 || cB.Attr&AttrDim == 0 {
		t.Fatalf("cell B expected bold cleared and dim kept, got %#x", cB.Attr)
	}

	cC := term.Cell(2, 0)
	if cC.Attr&(AttrBold|AttrDim) != 0 || cC.Attr&AttrStrikethrough == 0 {
		t.Fatalf("cell C expected bold|dim cleared and strikethrough kept, got %#x", cC.Attr)
	}

	cD := term.Cell(3, 0)
	if cD.Attr != 0 {
		t.Fatalf("cell D expected Attr=0 after 23..29 resets, got %#x", cD.Attr)
	}

	cE := term.Cell(4, 0)
	if !cE.FG.IsIndexed() || cE.FG.Index() != 196 || !cE.BG.IsIndexed() || cE.BG.Index() != 27 {
		t.Fatalf("cell E 256-color mismatch: FG=%#x BG=%#x", cE.FG, cE.BG)
	}

	cF := term.Cell(5, 0)
	if r, g, b := cF.FG.RGB(); !cF.FG.IsRGB() || r != 10 || g != 20 || b != 30 {
		t.Fatalf("cell F FG RGB mismatch: %#x (%d,%d,%d)", cF.FG, r, g, b)
	}
	if r, g, b := cF.BG.RGB(); !cF.BG.IsRGB() || r != 40 || g != 50 || b != 60 {
		t.Fatalf("cell F BG RGB mismatch: %#x (%d,%d,%d)", cF.BG, r, g, b)
	}

	cG := term.Cell(6, 0)
	if cG.Attr != AttrUnderline {
		t.Fatalf("cell G expected AttrUnderline from 4:3 (and 58 ignored), got %#x", cG.Attr)
	}
	if r, g, b := cG.FG.RGB(); !cG.FG.IsRGB() || r != 11 || g != 22 || b != 33 {
		t.Fatalf("cell G colon FG RGB mismatch: %#x (%d,%d,%d)", cG.FG, r, g, b)
	}
	if r, g, b := cG.BG.RGB(); !cG.BG.IsRGB() || r != 44 || g != 55 || b != 66 {
		t.Fatalf("cell G colon BG RGB mismatch: %#x (%d,%d,%d)", cG.BG, r, g, b)
	}

	cH := term.Cell(7, 0)
	if !cH.FG.IsIndexed() || cH.FG.Index() != 202 || !cH.BG.IsIndexed() || cH.BG.Index() != 17 {
		t.Fatalf("cell H colon indexed mismatch: FG=%#x BG=%#x", cH.FG, cH.BG)
	}

	cI := term.Cell(8, 0)
	if !cI.FG.IsIndexed() || cI.FG.Index() != 9 || !cI.BG.IsIndexed() || cI.BG.Index() != 12 {
		t.Fatalf("cell I bright ANSI mismatch: FG=%#x BG=%#x", cI.FG, cI.BG)
	}

	cJ := term.Cell(9, 0)
	if !cJ.FG.IsDefaultFG() || !cJ.BG.IsDefaultBG() {
		t.Fatalf("cell J expected default FG/BG after 39;49, got FG=%#x BG=%#x", cJ.FG, cJ.BG)
	}

	cL := term.Cell(11, 0)
	if cL.Attr != AttrDim {
		t.Fatalf("cell L expected AttrDim only, got %#x", cL.Attr)
	}
}

func TestCursorAndEditing(t *testing.T) {
	term := New(10, 5)

	// Write lines and test CUP, CHA, VPA, CUU, CUD, CUF, CUB, CNL, CPL.
	_, _ = term.Write([]byte("0123456789\r\nabcdefghij\r\nklmnopqrst"))
	_, _ = term.Write([]byte("\x1b[2;5H")) // row 2, col 5 (0-based 4, 1)
	term.Lock()
	x, y := term.Cursor()
	term.Unlock()
	if x != 4 || y != 1 {
		t.Fatalf("after CUP(2,5) cursor = (%d,%d), want (4,1)", x, y)
	}

	// EL 0 (cursor to EOL)
	_, _ = term.Write([]byte("\x1b[K"))
	if got := readRow(term, 1); got != "abcd      " {
		t.Fatalf("after EL 0 row 1 = %q, want %q", got, "abcd      ")
	}

	// EL 1 (start of line to cursor inclusive)
	_, _ = term.Write([]byte("\x1b[3;4H\x1b[1K")) // row 2, col 3 ('n')
	if got := readRow(term, 2); got != "    opqrst" {
		t.Fatalf("after EL 1 row 2 = %q, want %q", got, "    opqrst")
	}

	// EL 2 (entire line)
	_, _ = term.Write([]byte("\x1b[1;1H\x1b[2K"))
	if got := readRow(term, 0); got != "          " {
		t.Fatalf("after EL 2 row 0 = %q, want spaces", got)
	}

	// ICH & DCH
	_, _ = term.Write([]byte("\x1b[1;1Hhello\x1b[1;3H\x1b[2@"))
	if got := readRow(term, 0); got != "he  llo   " {
		t.Fatalf("after ICH(2) row 0 = %q, want %q", got, "he  llo   ")
	}
	_, _ = term.Write([]byte("\x1b[1;3H\x1b[2P"))
	if got := readRow(term, 0); got != "hello     " {
		t.Fatalf("after DCH(2) row 0 = %q, want %q", got, "hello     ")
	}

	// ECH
	_, _ = term.Write([]byte("\x1b[1;2H\x1b[3X"))
	if got := readRow(term, 0); got != "h   o     " {
		t.Fatalf("after ECH(3) row 0 = %q, want %q", got, "h   o     ")
	}

	// IL & DL
	term = New(6, 4)
	_, _ = term.Write([]byte("line0\r\nline1\r\nline2\r\nline3"))
	_, _ = term.Write([]byte("\x1b[2;1H\x1b[1L")) // insert 1 line at row 1
	if readRow(term, 0) != "line0 " || readRow(term, 1) != "      " || readRow(term, 2) != "line1 " || readRow(term, 3) != "line2 " {
		t.Fatalf("after IL(1): %q / %q / %q / %q", readRow(term, 0), readRow(term, 1), readRow(term, 2), readRow(term, 3))
	}
	_, _ = term.Write([]byte("\x1b[2;1H\x1b[1M")) // delete 1 line at row 1
	if readRow(term, 0) != "line0 " || readRow(term, 1) != "line1 " || readRow(term, 2) != "line2 " || readRow(term, 3) != "      " {
		t.Fatalf("after DL(1): %q / %q / %q / %q", readRow(term, 0), readRow(term, 1), readRow(term, 2), readRow(term, 3))
	}

	// ED 0, 1, 2
	_, _ = term.Write([]byte("\x1b[2;3H\x1b[0J"))
	if readRow(term, 0) != "line0 " || readRow(term, 1) != "li    " || readRow(term, 2) != "      " {
		t.Fatalf("after ED(0): %q / %q / %q", readRow(term, 0), readRow(term, 1), readRow(term, 2))
	}
	_, _ = term.Write([]byte("\x1b[2;2H\x1b[1J"))
	if readRow(term, 0) != "      " || readRow(term, 1) != "      " {
		t.Fatalf("after ED(1): %q / %q", readRow(term, 0), readRow(term, 1))
	}
	_, _ = term.Write([]byte("abc\x1b[2J"))
	if readRow(term, 1) != "      " {
		t.Fatalf("after ED(2): %q", readRow(term, 1))
	}

	// Pending wrap + CR LF must not skip a line
	term = New(5, 3)
	_, _ = term.Write([]byte("12345\r\nabcde"))
	if readRow(term, 0) != "12345" || readRow(term, 1) != "abcde" || readRow(term, 2) != "     " {
		t.Fatalf("pendingWrap CR LF failed: %q / %q / %q", readRow(term, 0), readRow(term, 1), readRow(term, 2))
	}

	// CNL, CPL, CHA, VPA, CUF, CUB, CUU, CUD
	_, _ = term.Write([]byte("\x1b[1;1H\x1b[2E\x1b[4G")) // down 2 to row 2, col 4 (0-based 3)
	term.Lock()
	x, y = term.Cursor()
	term.Unlock()
	if x != 3 || y != 2 {
		t.Fatalf("CNL+CHA cursor = (%d,%d), want (3,2)", x, y)
	}
	_, _ = term.Write([]byte("\x1b[1F\x1b[2d\x1b[3C\x1b[1D")) // up 1 col 0, VPA row 2, CUF 3 -> x=3, CUB 1 -> x=2
	term.Lock()
	x, y = term.Cursor()
	term.Unlock()
	if x != 2 || y != 1 {
		t.Fatalf("CPL+VPA+CUF+CUB cursor = (%d,%d), want (2,1)", x, y)
	}
}

func TestScrollRegionDECSTBM(t *testing.T) {
	term := New(8, 5)
	_, _ = term.Write([]byte("header\r\nrow1\r\nrow2\r\nrow3\r\nfooter"))

	// Set scroll region to lines 2..4 (1-based) -> 0-based rows 1..3.
	_, _ = term.Write([]byte("\x1b[2;4r"))
	// Move to bottom of scroll region (row 4, 0-based 3) and write \n -> should scroll rows 1..3 up.
	_, _ = term.Write([]byte("\x1b[4;1H\nrow4"))

	if got := readRow(term, 0); got != "header  " {
		t.Fatalf("header modified: %q", got)
	}
	if got := readRow(term, 1); got != "row2    " {
		t.Fatalf("row 1 = %q, want %q", got, "row2    ")
	}
	if got := readRow(term, 2); got != "row3    " {
		t.Fatalf("row 2 = %q, want %q", got, "row3    ")
	}
	if got := readRow(term, 3); got != "row4    " {
		t.Fatalf("row 3 = %q, want %q", got, "row4    ")
	}
	if got := readRow(term, 4); got != "footer  " {
		t.Fatalf("footer modified: %q", got)
	}

	// Reverse Index (ESC M) at top of scroll region (row 2, 0-based 1) scrolls rows 1..3 down.
	_, _ = term.Write([]byte("\x1b[2;1H\x1bMtop"))
	if got := readRow(term, 0); got != "header  " {
		t.Fatalf("header modified on RI: %q", got)
	}
	if got := readRow(term, 1); got != "top     " {
		t.Fatalf("row 1 after RI = %q, want %q", got, "top     ")
	}
	if got := readRow(term, 2); got != "row2    " {
		t.Fatalf("row 2 after RI = %q, want %q", got, "row2    ")
	}
	if got := readRow(term, 3); got != "row3    " {
		t.Fatalf("row 3 after RI = %q, want %q", got, "row3    ")
	}
	if got := readRow(term, 4); got != "footer  " {
		t.Fatalf("footer modified on RI: %q", got)
	}

	// SU / SD within scroll region
	_, _ = term.Write([]byte("\x1b[1S"))
	if got := readRow(term, 1); got != "row2    " {
		t.Fatalf("after SU(1) row 1 = %q, want %q", got, "row2    ")
	}
	_, _ = term.Write([]byte("\x1b[1T"))
	if got := readRow(term, 1); got != "        " || readRow(term, 2) != "row2    " {
		t.Fatalf("after SD(1) rows = %q / %q", readRow(term, 1), readRow(term, 2))
	}
}

func TestAltScreen(t *testing.T) {
	term := New(10, 3)
	_, _ = term.Write([]byte("primary\x1b[2;4H"))

	term.Lock()
	if term.Mode()&ModeAltScreen != 0 {
		t.Fatalf("expected ModeAltScreen off initially")
	}
	term.Unlock()

	// Enter alt screen (?1049h)
	_, _ = term.Write([]byte("\x1b[?1049halt"))
	term.Lock()
	altActive := term.Mode()&ModeAltScreen != 0
	ax, ay := term.Cursor()
	term.Unlock()
	if !altActive {
		t.Fatalf("expected ModeAltScreen on after ?1049h")
	}
	if ax != 3 || ay != 0 {
		t.Fatalf("alt cursor = (%d,%d), want (3,0)", ax, ay)
	}
	if got := readRow(term, 0); got != "alt       " {
		t.Fatalf("alt row 0 = %q", got)
	}

	// Exit alt screen (?1049l) -> restores primary screen and cursor
	_, _ = term.Write([]byte("\x1b[?1049l"))
	term.Lock()
	altAfter := term.Mode()&ModeAltScreen != 0
	px, py := term.Cursor()
	term.Unlock()
	if altAfter {
		t.Fatalf("expected ModeAltScreen off after ?1049l")
	}
	if px != 3 || py != 1 {
		t.Fatalf("restored primary cursor = (%d,%d), want (3,1)", px, py)
	}
	if got := readRow(term, 0); got != "primary   " {
		t.Fatalf("primary row 0 = %q, want %q", got, "primary   ")
	}
}

func TestOSCAndIgnoredStrings(t *testing.T) {
	term := New(20, 4)

	var clipSel string
	var clipData []byte
	term.OnClipboard = func(sel string, data []byte) {
		clipSel = sel
		clipData = append([]byte(nil), data...)
	}

	// OSC 0 terminated by BEL
	_, _ = term.Write([]byte("\x1b]0;Gemtty Título\a"))
	term.Lock()
	title := term.Title()
	term.Unlock()
	if title != "Gemtty Título" {
		t.Fatalf("OSC 0 title = %q, want %q", title, "Gemtty Título")
	}

	// OSC 2 terminated by ST (ESC \)
	_, _ = term.Write([]byte("\x1b]2;Neovim — main.go\x1b\\"))
	term.Lock()
	title = term.Title()
	term.Unlock()
	if title != "Neovim — main.go" {
		t.Fatalf("OSC 2 title = %q, want %q", title, "Neovim — main.go")
	}

	// OSC 7 CWD
	_, _ = term.Write([]byte("\x1b]7;file://localhost/home/user/my%20repo\x1b\\"))
	term.Lock()
	cwd := term.CWD()
	term.Unlock()
	if cwd != "/home/user/my repo" {
		t.Fatalf("OSC 7 cwd = %q, want %q", cwd, "/home/user/my repo")
	}

	// OSC 52 clipboard
	payload := base64.StdEncoding.EncodeToString([]byte("copied text"))
	_, _ = term.Write([]byte("\x1b]52;c;" + payload + "\a"))
	if clipSel != "c" || string(clipData) != "copied text" {
		t.Fatalf("OSC 52 got (%q, %q), want (%q, %q)", clipSel, string(clipData), "c", "copied text")
	}

	// Ignored DCS, APC, PM, SOS must not print to grid.
	_, _ = term.Write([]byte("\x1bPq#0;2;0;0;0\x1b\\\x1b_Gi=1,a=T;AAAA\x1b\\\x1b^pm\x1b\\\x1bXsos\x1b\\OK"))
	if got := readRow(term, 0); got != "OK                  " {
		t.Fatalf("after ignored strings row 0 = %q, want %q", got, "OK                  ")
	}
}

func TestOSC8AndBell(t *testing.T) {
	term := New(30, 5)
	bellCount := 0
	term.OnBell = func() {
		bellCount++
	}

	_, _ = term.Write([]byte("hi \x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\ !\a"))
	if bellCount != 1 {
		t.Fatalf("bellCount = %d, want 1", bellCount)
	}

	term.Lock()
	cPlain := term.Cell(0, 0)
	cLink := term.Cell(4, 0)
	cAfter := term.Cell(8, 0)
	uri := term.HyperlinkURILocked(cLink.LinkID)
	term.Unlock()

	if cPlain.LinkID != 0 || cAfter.LinkID != 0 {
		t.Fatalf("plain cells should have LinkID 0, got %d and %d", cPlain.LinkID, cAfter.LinkID)
	}
	if cLink.LinkID == 0 || uri != "https://example.com" {
		t.Fatalf("link cell got (LinkID=%d, uri=%q), want non-zero and %q", cLink.LinkID, uri, "https://example.com")
	}
}

func TestDECSCRCAndReplies(t *testing.T) {
	term := New(20, 10)
	var replies [][]byte
	term.OnReply = func(r []byte) {
		replies = append(replies, append([]byte(nil), r...))
	}

	// DECSC / DECRC (ESC 7 / ESC 8) preserves position and SGR pen.
	_, _ = term.Write([]byte("\x1b[3;6H\x1b[1;38;5;42m\x1b7"))
	_, _ = term.Write([]byte("\x1b[8;15H\x1b[0mX"))
	_, _ = term.Write([]byte("\x1b8Y"))

	term.Lock()
	x, y := term.Cursor()
	cY := term.Cell(5, 2)
	term.Unlock()
	if x != 6 || y != 2 {
		t.Fatalf("after ESC 8 + 'Y', cursor = (%d,%d), want (6,2)", x, y)
	}
	if cY.Char != 'Y' || cY.Attr&AttrBold == 0 || !cY.FG.IsIndexed() || cY.FG.Index() != 42 {
		t.Fatalf("cell Y did not preserve saved pen: %+v", cY)
	}

	// CSI s / CSI u
	_, _ = term.Write([]byte("\x1b[5;10H\x1b[s\x1b[1;1H\x1b[u"))
	term.Lock()
	x, y = term.Cursor()
	term.Unlock()
	if x != 9 || y != 4 {
		t.Fatalf("after CSI s / CSI u, cursor = (%d,%d), want (9,4)", x, y)
	}

	// DSR (6n) and DA (c)
	_, _ = term.Write([]byte("\x1b[6n\x1b[c"))
	if len(replies) != 2 {
		t.Fatalf("expected 2 replies, got %d", len(replies))
	}
	if string(replies[0]) != "\x1b[5;10R" {
		t.Fatalf("DSR reply = %q, want %q", string(replies[0]), "\x1b[5;10R")
	}
	if !bytes.HasPrefix(replies[1], []byte("\x1b[?")) || !bytes.HasSuffix(replies[1], []byte("c")) {
		t.Fatalf("unexpected DA reply = %q", string(replies[1]))
	}
}

func TestUTF8AndWideChars(t *testing.T) {
	term := New(8, 3)

	// Split a 3-byte UTF-8 rune ('─' = E2 94 80) and a 4-byte emoji ('🚀' = F0 9F 9A 80) across Write calls.
	raw := []byte("Olá ─ 中🚀")
	_, _ = term.Write(raw[:5])
	_, _ = term.Write(raw[5:9])
	_, _ = term.Write(raw[9:])

	term.Lock()
	// Row 0: O(0) l(1) á(2) ' '(3) ─(4) ' '(5) 中(6,7)
	// Then 🚀 wraps to row 1 (0,1)! Wait: 0..7 is 8 cols, so 中 fits at 6,7 with pendingWrap; 🚀 wraps to (0,1)!
	c0 := term.Cell(0, 0)
	c2 := term.Cell(2, 0)
	c4 := term.Cell(4, 0)
	c6 := term.Cell(6, 0)
	c7 := term.Cell(7, 0)
	r1c0 := term.Cell(0, 1)
	r1c1 := term.Cell(1, 1)
	term.Unlock()

	if c0.Char != 'O' || c2.Char != 'á' || c4.Char != '─' {
		t.Fatalf("UTF-8 mismatch: %c %c %c", c0.Char, c2.Char, c4.Char)
	}
	if c6.Char != '中' || c6.Attr&AttrWide == 0 || c7.Attr&AttrWideContinuation == 0 {
		t.Fatalf("wide CJK cell mismatch: c6=%+v c7=%+v", c6, c7)
	}
	if r1c0.Char != '🚀' || r1c0.Attr&AttrWide == 0 || r1c1.Attr&AttrWideContinuation == 0 {
		t.Fatalf("wide emoji wrap mismatch: r1c0=%+v r1c1=%+v", r1c0, r1c1)
	}

	// Overwriting the continuation half of a wide char clears the leading half.
	_, _ = term.Write([]byte("\x1b[1;8HZ"))
	term.Lock()
	c6After := term.Cell(6, 0)
	c7After := term.Cell(7, 0)
	term.Unlock()
	if c6After.Char != ' ' || c6After.Attr&AttrWide != 0 || c7After.Char != 'Z' {
		t.Fatalf("overwriting wide continuation did not clean lead cell: c6=%+v c7=%+v", c6After, c7After)
	}

	// G0/G1 DEC Special Graphics via ESC ( 0 and SO/SI (\x0e / \x0f).
	term2 := New(6, 2)
	_, _ = term2.Write([]byte("\x1b)0\x0elqqk\x0fA"))
	if got := readRow(term2, 0); got != "┌──┐A " {
		t.Fatalf("DEC Special Graphics row = %q, want %q", got, "┌──┐A ")
	}
}

func TestModesResizeResetAndConcurrency(t *testing.T) {
	term := New(10, 4)
	_, _ = term.Write([]byte("\x1b[?1;25;1000;1002;1003;1006;2004;2026h\x1b[?25l"))

	term.Lock()
	m := term.Mode()
	vis := term.CursorVisible()
	term.Unlock()

	wantModes := ModeAppCursor | ModeMouseButton | ModeMouseMotion | ModeMouseAny | ModeMouseSGR | ModeBracketedPaste | ModeSyncOutput
	if m != wantModes {
		t.Fatalf("Mode() = %#x, want %#x", m, wantModes)
	}
	if vis {
		t.Fatalf("expected CursorVisible false after ?25l")
	}

	// Resize preserves content and updates Size.
	_, _ = term.Write([]byte("hello"))
	term.Resize(6, 2)
	term.Lock()
	cols, rows := term.Size()
	term.Unlock()
	if cols != 6 || rows != 2 {
		t.Fatalf("Size() = (%d,%d), want (6,2)", cols, rows)
	}
	if got := readRow(term, 0); got != "hello " {
		t.Fatalf("after Resize row 0 = %q, want %q", got, "hello ")
	}

	// RIS (ESC c) resets everything.
	_, _ = term.Write([]byte("\x1bc"))
	term.Lock()
	if term.Mode() != 0 || !term.CursorVisible() {
		t.Fatalf("after RIS mode=%#x vis=%v", term.Mode(), term.CursorVisible())
	}
	term.Unlock()
	if got := readRow(term, 0); got != "      " {
		t.Fatalf("after RIS row 0 = %q, want spaces", got)
	}

	// Concurrent Write / Resize / Read stress test.
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = term.Write([]byte("\x1b[38:2::1:2:3mOlá\r\n"))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			term.Resize(10+(i%5), 4+(i%3))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			term.Lock()
			c, r := term.Size()
			_ = term.Cell(c-1, r-1)
			_, _ = term.Cursor()
			_ = term.Mode()
			term.Unlock()
		}
	}()
	wg.Wait()
}

func TestOnAPCOnOSCAndOnReset(t *testing.T) {
	term := New(20, 4)

	var apcs [][]byte
	var oscs []struct {
		code    int
		payload string
	}
	resets := 0

	term.OnAPC = func(body []byte) {
		// Verify callback runs outside term.Lock() without deadlocking.
		term.Lock()
		_, _ = term.Cursor()
		term.Unlock()
		apcs = append(apcs, append([]byte(nil), body...))
	}
	term.OnOSC = func(code int, payload string) {
		term.Lock()
		_, _ = term.Size()
		term.Unlock()
		oscs = append(oscs, struct {
			code    int
			payload string
		}{code: code, payload: payload})
	}
	term.OnReset = func() {
		term.Lock()
		_, _ = term.Cursor()
		term.Unlock()
		resets++
	}

	// APC split across Write calls and followed by normal text.
	apcSeq := "\x1b_Gi=1,a=T;AAAA\x1b\\OK"
	_, _ = term.Write([]byte(apcSeq[:7]))
	_, _ = term.Write([]byte(apcSeq[7:]))
	if len(apcs) != 1 || string(apcs[0]) != "Gi=1,a=T;AAAA" {
		t.Fatalf("OnAPC got %q, want %q", apcs, "Gi=1,a=T;AAAA")
	}
	if got := readRow(term, 0); got != "OK                  " {
		t.Fatalf("after APC row 0 = %q, want %q", got, "OK                  ")
	}

	// APC 4 MiB limit enforcement.
	over := "G" + strings.Repeat("A", maxAPCBytes+128)
	_, _ = term.Write([]byte("\x1b_" + over + "\x1b\\"))
	if len(apcs) != 2 || len(apcs[1]) != maxAPCBytes {
		t.Fatalf("APC limit got len=%d, want %d", len(apcs[1]), maxAPCBytes)
	}

	// Aborted APC via CAN (0x18) must not invoke OnAPC.
	_, _ = term.Write([]byte("\x1b_Gi=2;PART\x18Z"))
	if len(apcs) != 2 {
		t.Fatalf("aborted APC unexpectedly dispatched: len=%d", len(apcs))
	}

	// OSC 1337 terminated by BEL and ST, plus standard OSC 0 does not fire OnOSC.
	_, _ = term.Write([]byte("\x1b]0;Title\x07\x1b]1337;File=inline=1:QQ==\x07\x1b]1337;File=inline=0:QkI=\x1b\\"))
	if len(oscs) != 2 {
		t.Fatalf("expected 2 OnOSC calls, got %d (%+v)", len(oscs), oscs)
	}
	if oscs[0].code != 1337 || oscs[0].payload != "File=inline=1:QQ==" {
		t.Fatalf("oscs[0] = %+v", oscs[0])
	}
	if oscs[1].code != 1337 || oscs[1].payload != "File=inline=0:QkI=" {
		t.Fatalf("oscs[1] = %+v", oscs[1])
	}

	// RIS (\x1bc) invokes OnReset and clears grid.
	_, _ = term.Write([]byte("\x1bc"))
	if resets != 1 {
		t.Fatalf("OnReset count = %d, want 1", resets)
	}
	if got := readRow(term, 0); got != "                    " {
		t.Fatalf("after RIS row 0 = %q, want spaces", got)
	}
}
