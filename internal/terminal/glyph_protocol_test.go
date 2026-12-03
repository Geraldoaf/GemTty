package terminal

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"gemtty/internal/vt"
)

func newGlyphTestInstance(cols, rows int) (*Instance, *mockStream) {
	ms := &mockStream{}
	inst := &Instance{
		Session:  ms,
		VT:       vt.New(cols, rows),
		Cols:     cols,
		Rows:     rows,
		rowBuf:   make([]resolvedCell, cols),
		parser:   newStreamParser(),
		imgMgr:   newImageManager(),
		glyphMgr: newGlyphManager(),
	}
	inst.attachVTCallbacks()
	inst.charW.Store(10)
	inst.charH.Store(20)
	return inst, ms
}

func TestGlyphProtocolCapabilitiesAndQuery(t *testing.T) {
	inst, ms := newGlyphTestInstance(80, 24)
	defer inst.Close()

	// Verb s
	inst.writeVT([]byte("\x1b_25a1;s\x1b\\"))
	if got, want := ms.WrittenString(), "\x1b_25a1;s;fmt=vg\x1b\\"; got != want {
		t.Fatalf("verb s: got %q, want %q", got, want)
	}
	ms.ResetWritten()

	// Verb q unregistered
	inst.writeVT([]byte("\x1b_25a1;q;cp=100000\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "\x1b_25a1;q;cp=100000;status=\x1b\\") {
		t.Fatalf("verb q unregistered: got %q", got)
	}
	ms.ResetWritten()

	// Verb q grapheme unsupported
	inst.writeVT([]byte("\x1b_25a1;q;grapheme=a\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "reason=unsupported") {
		t.Fatalf("verb q grapheme: got %q", got)
	}
	ms.ResetWritten()

	// Verb q malformed
	for _, seq := range []string{
		"\x1b_25a1;q\x1b\\",
		"\x1b_25a1;q;cp=zzzz\x1b\\",
		"\x1b_25a1;q;foo=bar\x1b\\",
	} {
		ms.ResetWritten()
		inst.writeVT([]byte(seq))
		if got := ms.WrittenString(); !strings.Contains(got, "reason=malformed_query") {
			t.Fatalf("verb q malformed (%q): got %q", seq, got)
		}
	}
	ms.ResetWritten()

	// Register U+100000 and query again
	inst.writeVT([]byte("\x1b_25a1;r;cp=100000;fmt=vg;fill=nonzero,#ff0000:M 0 0 L 1 0 L 1 1 L 0 1 Z\x1b\\"))
	if got := ms.WrittenString(); got != "" {
		t.Fatalf("default reply=1 should be silent on success, got %q", got)
	}

	inst.writeVT([]byte("\x1b_25a1;q;cp=100000\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=glossary") {
		t.Fatalf("verb q registered: got %q, want status=glossary", got)
	}
}

func TestGlyphProtocolNamespaceAndFormats(t *testing.T) {
	inst, ms := newGlyphTestInstance(80, 24)
	defer inst.Close()

	// Out of namespace in r
	for _, cp := range []string{"41", "fffff", "100400"} {
		ms.ResetWritten()
		inst.writeVT([]byte(fmt.Sprintf("\x1b_25a1;r;cp=%s;fmt=vg;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\", cp)))
		got := ms.WrittenString()
		if !strings.Contains(got, "status=1;reason=out_of_namespace") {
			t.Fatalf("cp=%s expected out_of_namespace, got %q", cp, got)
		}
	}

	// Out of namespace in c
	ms.ResetWritten()
	inst.writeVT([]byte("\x1b_25a1;c;cp=41\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=1;reason=out_of_namespace") {
		t.Fatalf("clear cp=41 expected out_of_namespace, got %q", got)
	}

	// Unsupported format
	ms.ResetWritten()
	inst.writeVT([]byte("\x1b_25a1;r;cp=100001;fmt=png;iVBORw0KGgo=\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=1;reason=unsupported_format") {
		t.Fatalf("fmt=png expected unsupported_format, got %q", got)
	}

	// Boundary slots U+100000 and U+1003FF must succeed
	for _, cp := range []string{"100000", "1003ff"} {
		ms.ResetWritten()
		inst.writeVT([]byte(fmt.Sprintf("\x1b_25a1;r;cp=%s;fmt=vg;reply=2;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\", cp)))
		if got := ms.WrittenString(); !strings.Contains(got, "status=0") {
			t.Fatalf("boundary cp=%s expected status=0, got %q", cp, got)
		}
	}
}

func TestGlyphProtocolReplyModesAndClear(t *testing.T) {
	inst, ms := newGlyphTestInstance(80, 24)
	defer inst.Close()

	// reply=0: silent on success AND silent on error
	inst.writeVT([]byte("\x1b_25a1;r;cp=100010;fmt=vg;reply=0;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\"))
	inst.writeVT([]byte("\x1b_25a1;r;cp=41;fmt=vg;reply=0;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\"))
	if got := ms.WrittenString(); got != "" {
		t.Fatalf("reply=0 must not reply, got %q", got)
	}

	// reply=1: silent on success, replies on error
	inst.writeVT([]byte("\x1b_25a1;r;cp=100011;fmt=vg;reply=1;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\"))
	if got := ms.WrittenString(); got != "" {
		t.Fatalf("reply=1 must be silent on success, got %q", got)
	}
	inst.writeVT([]byte("\x1b_25a1;r;cp=100011;fmt=svg;reply=1;bad\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=1;reason=unsupported_format") {
		t.Fatalf("reply=1 must reply on error, got %q", got)
	}
	ms.ResetWritten()

	// reply=2: always replies
	inst.writeVT([]byte("\x1b_25a1;r;cp=100012;fmt=vg;reply=2;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\"))
	if got := ms.WrittenString(); got != "\x1b_25a1;r;cp=100012;status=0\x1b\\" {
		t.Fatalf("reply=2 success: got %q", got)
	}
	ms.ResetWritten()

	// Clear single slot with reply=2
	inst.writeVT([]byte("\x1b_25a1;c;cp=100010;reply=2\x1b\\"))
	if got := ms.WrittenString(); got != "\x1b_25a1;c;cp=100010;status=0\x1b\\" {
		t.Fatalf("c single slot reply=2: got %q", got)
	}
	if _, ok := inst.glyphMgr.lookup(0x100010); ok {
		t.Fatalf("slot 100010 should be cleared")
	}
	if _, ok := inst.glyphMgr.lookup(0x100011); !ok {
		t.Fatalf("slot 100011 should remain registered")
	}
	ms.ResetWritten()

	// Clear all with reply=0 (silent) then re-register & clear all with reply=2
	inst.writeVT([]byte("\x1b_25a1;c;reply=0\x1b\\"))
	if got := ms.WrittenString(); got != "" {
		t.Fatalf("c reply=0 should be silent, got %q", got)
	}
	if _, ok := inst.glyphMgr.lookup(0x100011); ok {
		t.Fatalf("slot 100011 should be cleared after global c")
	}

	inst.writeVT([]byte("\x1b_25a1;r;cp=100020;fmt=vg;fill=nonzero,fg:M 0 0 L 1 0 L 1 1 Z\x1b\\"))
	inst.writeVT([]byte("\x1b_25a1;c;reply=2\x1b\\"))
	if got := ms.WrittenString(); got != "\x1b_25a1;c;status=0\x1b\\" {
		t.Fatalf("c all reply=2: got %q", got)
	}
	if _, ok := inst.glyphMgr.lookup(0x100020); ok {
		t.Fatalf("slot 100020 should be cleared")
	}
}

func TestGlyphProtocolPayloadLimitsAndSyntaxErrors(t *testing.T) {
	inst, ms := newGlyphTestInstance(80, 24)
	defer inst.Close()

	// > 32 KiB payload -> outline_too_large
	huge := "fill=nonzero,fg:M 0 0 " + strings.Repeat("L 1 1 ", 6000) + "Z"
	if len(huge) <= maxGlyphPayloadBytes {
		t.Fatalf("test setup error: payload too small (%d)", len(huge))
	}
	inst.writeVT([]byte("\x1b_25a1;r;cp=100001;fmt=vg;" + huge + "\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "reason=outline_too_large") {
		t.Fatalf("expected outline_too_large for >32KiB, got %q", got)
	}
	ms.ResetWritten()

	// > 128 layers -> outline_too_large
	manyLayers := strings.Repeat("fill=nonzero,fg:M 0 0 L 1 1 Z|", 129) + "fill=nonzero,fg:M 0 0 L 1 1 Z"
	inst.writeVT([]byte("\x1b_25a1;r;cp=100001;fmt=vg;" + manyLayers + "\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "reason=outline_too_large") {
		t.Fatalf("expected outline_too_large for >128 layers, got %q", got)
	}
	ms.ResetWritten()

	// > 2048 segments -> outline_too_large (keep under 32 KiB)
	tooManySegs := "fill=nonzero,fg:M 0 0 " + strings.Repeat("H 1 ", 2050) + "Z"
	if len(tooManySegs) > maxGlyphPayloadBytes {
		t.Fatalf("test setup error: payload exceeded 32 KiB (%d)", len(tooManySegs))
	}
	inst.writeVT([]byte("\x1b_25a1;r;cp=100001;fmt=vg;" + tooManySegs + "\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "reason=outline_too_large") {
		t.Fatalf("expected outline_too_large for >2048 segments, got %q", got)
	}
	ms.ResetWritten()

	// Syntax errors -> malformed_payload
	badCases := []string{
		"\x1b_25a1;r;cp=100001;fmt=vg\x1b\\",
		"\x1b_25a1;r;cp=100001;fmt=vg;vb=0,0,0,10;fill=nonzero,fg:M 0 0 L 1 1 Z\x1b\\",
		"\x1b_25a1;r;cp=100001;fmt=vg;fit=bogus;fill=nonzero,fg:M 0 0 L 1 1 Z\x1b\\",
		"\x1b_25a1;r;cp=100001;fmt=vg;width=3;fill=nonzero,fg:M 0 0 L 1 1 Z\x1b\\",
		"\x1b_25a1;r;cp=100001;fmt=vg;fill=nonzero,#123:M 0 0 L 1 1 Z\x1b\\",
		"\x1b_25a1;r;cp=100001;fmt=vg;fill=nonzero,fg:L 1 1\x1b\\",
	}
	for _, seq := range badCases {
		ms.ResetWritten()
		inst.writeVT([]byte(seq))
		if got := ms.WrittenString(); !strings.Contains(got, "reason=malformed_payload") {
			t.Fatalf("expected malformed_payload for %q, got %q", seq, got)
		}
	}
}

func TestGlyphVGRasterizeFillStrokeFGAndClip(t *testing.T) {
	mgr := newGlyphManager()

	// 1. Solid #rrggbb fill + fg@0.5 fill
	reply := ""
	mgr.handleAPC([]byte("25a1;r;cp=100000;fmt=vg;vb=0,0,20,20;fit=stretch;fill=nonzero,#ff0000:M 0 0 H 10 V 20 H 0 Z|fill=nonzero,fg@0.5:M 10 0 H 20 V 20 H 10 Z"), func(b []byte) {
		reply = string(b)
	})
	if reply != "" {
		t.Fatalf("unexpected error reply: %s", reply)
	}
	entry, ok := mgr.lookup(0x100000)
	if !ok {
		t.Fatalf("entry missing")
	}
	fg := color.NRGBA{R: 0, G: 200, B: 100, A: 255}
	img := entry.rasterize(20, 20, fg)
	if img == nil {
		t.Fatalf("rasterize returned nil")
	}
	leftPx := img.RGBAAt(4, 10)
	if leftPx.R != 255 || leftPx.G != 0 || leftPx.B != 0 || leftPx.A != 255 {
		t.Fatalf("left fill pixel = %+v, want red opaque", leftPx)
	}
	rightPx := img.RGBAAt(15, 10)
	// Premultiplied fg@0.5: A ~= 128, G ~= 100, B ~= 50
	if rightPx.A < 120 || rightPx.A > 135 || rightPx.G < 90 || rightPx.G > 110 || rightPx.R != 0 {
		t.Fatalf("right fg@0.5 pixel = %+v", rightPx)
	}

	// 2. Even-odd hole test (concentric squares both CW)
	mgr.handleAPC([]byte("25a1;r;cp=100001;fmt=vg;vb=0,0,20,20;fill=evenodd,#00ff00:M 2 2 H 18 V 18 H 2 Z M 6 6 H 14 V 14 H 6 Z"), func(b []byte) {
		reply = string(b)
	})
	if reply != "" {
		t.Fatalf("evenodd register failed: %s", reply)
	}
	e2, _ := mgr.lookup(0x100001)
	img2 := e2.rasterize(20, 20, fg)
	if px := img2.RGBAAt(4, 4); px.G != 255 || px.A != 255 {
		t.Fatalf("outer ring should be green, got %+v", px)
	}
	if px := img2.RGBAAt(10, 10); px.A != 0 {
		t.Fatalf("inner hole with evenodd should be transparent, got %+v", px)
	}

	// 3. Stroke with fg, round cap/join, and SVG curves/arcs (C, S, Q, T, A)
	mgr.handleAPC([]byte("25a1;r;cp=100002;fmt=vg;vb=0,0,24,24;stroke=4/round,fg:M 4 12 L 20 12|stroke=2/square,#0000ff:M 4 4 Q 12 0 20 4 T 20 20 C 18 22 6 22 4 20 S 2 10 4 4 A 8 8 0 0112 12"), func(b []byte) {
		reply = string(b)
	})
	if reply != "" {
		t.Fatalf("stroke+curves register failed: %s", reply)
	}
	e3, _ := mgr.lookup(0x100002)
	img3 := e3.rasterize(24, 24, color.NRGBA{R: 250, G: 240, B: 10, A: 255})
	center := img3.RGBAAt(12, 12)
	if center.A == 0 {
		t.Fatalf("stroke center pixel should be painted, got %+v", center)
	}

	// 4. Clip + Gradient + Matrix
	mgr.handleAPC([]byte("25a1;r;cp=100003;fmt=vg;vb=0,0,20,20;clip=1,nonzero:M 0 0 H 10 V 20 H 0 Z|fill=nonzero,lin(0 0 20 0,#ff0000 0%,#0000ff 100%),m 1 0 0 1 0 0:M 0 0 H 20 V 20 H 0 Z|fill=nonzero,rad(15 10 4,#ffffff 0%,#00ff00 100%):M 11 6 H 19 V 14 H 11 Z"), func(b []byte) {
		reply = string(b)
	})
	if reply != "" {
		t.Fatalf("clip+gradient register failed: %s", reply)
	}
	e4, _ := mgr.lookup(0x100003)
	img4 := e4.rasterize(20, 20, fg)
	// x=2 should be clipped inside [0,10) and reddish
	if px := img4.RGBAAt(2, 10); px.A == 0 || px.R <= px.B {
		t.Fatalf("clipped gradient left pixel = %+v", px)
	}
	// x=18, y=2 should be clipped out (transparent) because clip=1 only covered the linear gradient layer and not x=18
	if px := img4.RGBAAt(18, 2); px.A != 0 {
		t.Fatalf("outside clip region should be transparent, got %+v", px)
	}
	// x=15, y=10 is center of radial gradient on 3rd layer (unclipped) -> near white
	if px := img4.RGBAAt(15, 10); px.R < 200 || px.G < 200 || px.B < 200 || px.A != 255 {
		t.Fatalf("radial gradient center pixel = %+v, want near white", px)
	}
}

func TestGlyphRISResetAndBufferPreservation(t *testing.T) {
	inst, ms := newGlyphTestInstance(40, 10)
	defer inst.Close()

	// Register width=2 glyph at U+100005
	inst.writeVT([]byte("\x1b_25a1;r;cp=100005;fmt=vg;width=2;reply=2;fill=nonzero,#112233:M 0 0 L 1 0 L 1 1 L 0 1 Z\x1b\\"))
	if got := ms.WrittenString(); got != "\x1b_25a1;r;cp=100005;status=0\x1b\\" {
		t.Fatalf("register ack mismatch: got %q", got)
	}
	ms.ResetWritten()

	// Write the glyph codepoint followed by space and text into VT
	inst.writeVT([]byte("hi \U00100005 ok"))

	// Verify VT buffer still holds U+100005 intact for selection/search/copy
	inst.VT.Lock()
	c3 := inst.VT.Cell(3, 0)
	c4 := inst.VT.Cell(4, 0)
	inst.VT.Unlock()
	if c3.Char != 0x100005 || c4.Char != ' ' {
		t.Fatalf("unexpected VT cells: c3=%U c4=%U", c3.Char, c4.Char)
	}

	matches := inst.FindMatches("\U00100005")
	if len(matches) != 1 || matches[0].StartCol != 3 {
		t.Fatalf("FindMatches should locate glyph codepoint in buffer, got %+v", matches)
	}

	inst.StartSelection(0, 0, 1)
	inst.UpdateSelection(7, 0)
	inst.FinishSelection()
	if sel := inst.SelectedText(); sel != "hi \U00100005 ok" {
		t.Fatalf("SelectedText = %q, want %q", sel, "hi \U00100005 ok")
	}

	// Verify query shows registered
	inst.writeVT([]byte("\x1b_25a1;q;cp=100005\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=glossary") {
		t.Fatalf("expected status=glossary before RIS, got %q", got)
	}
	ms.ResetWritten()

	// Send RIS (\x1bc) -> triggers OnReset -> clears glossary
	inst.writeVT([]byte("\x1bc"))
	inst.writeVT([]byte("\x1b_25a1;q;cp=100005\x1b\\"))
	if got := ms.WrittenString(); !strings.Contains(got, "status=\x1b\\") {
		t.Fatalf("expected glossary cleared after RIS, got %q", got)
	}
}

func TestGlyphVGFitAlignMatrixAndStrictClip(t *testing.T) {
	mgr := newGlyphManager()
	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	// fit=contain with align=0,0 on 10x20 target for 10x10 viewBox -> occupies top 10x10
	mgr.handleAPC([]byte("25a1;r;cp=100030;fmt=vg;vb=0,0,10,10;fit=contain;align=0,0;fill=nonzero,#11223344:M 0 0 H 10 V 10 H 0 Z"), nil)
	eContain, ok := mgr.lookup(0x100030)
	if !ok {
		t.Fatalf("slot 100030 not found")
	}
	if eContain.usesFG {
		t.Fatalf("usesFG should be false for fixed #rrggbbaa color")
	}
	imgContain := eContain.rasterize(10, 20, fg)
	if px := imgContain.RGBAAt(5, 5); px.A == 0 {
		t.Fatalf("top half should be filled in contain align=0,0, got %+v", px)
	}
	if px := imgContain.RGBAAt(5, 15); px.A != 0 {
		t.Fatalf("bottom half should be transparent in contain align=0,0, got %+v", px)
	}

	// fit=cover with path overflowing viewBox -> strictly clipped to W x H (no panic/OOB)
	mgr.handleAPC([]byte("25a1;r;cp=100031;fmt=vg;vb=0,0,10,10;fit=cover;align=0.5,0.5;fill=nonzero,#ff0000,m 2 0 0 2 -5 -5:M 0 0 H 20 V 20 H 0 Z"), nil)
	eCover, ok := mgr.lookup(0x100031)
	if !ok {
		t.Fatalf("slot 100031 not found")
	}
	imgCover := eCover.rasterize(10, 20, fg)
	if imgCover.Bounds().Dx() != 10 || imgCover.Bounds().Dy() != 20 {
		t.Fatalf("unexpected bounds %v", imgCover.Bounds())
	}
	if px := imgCover.RGBAAt(9, 19); px.R != 255 || px.A != 255 {
		t.Fatalf("cover+matrix pixel at corner = %+v, want opaque red", px)
	}
}
