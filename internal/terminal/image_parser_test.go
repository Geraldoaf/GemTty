package terminal

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gemtty/internal/vt"
)

type mockStream struct {
	mu      sync.Mutex
	written bytes.Buffer
}

func (m *mockStream) Read(p []byte) (int, error) { return 0, nil }
func (m *mockStream) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.written.Write(p)
}
func (m *mockStream) WrittenString() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.written.String()
}
func (m *mockStream) ResetWritten() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.written.Reset()
}
func (m *mockStream) Resize(rows, cols int) error { return nil }
func (m *mockStream) Title() string               { return "mock" }
func (m *mockStream) WorkingDir() string          { return "" }
func (m *mockStream) Close() error                { return nil }

func makeTinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 80, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestStreamParserMixedAndSplitChunks(t *testing.T) {
	p := newStreamParser()

	pngBytes := makeTinyPNG(t, 4, 4)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	stream := "hello \x1b]0;WindowTitle\x07world\n" +
		"\x1b]1337;File=inline=1;width=10:" + b64 + "\x07" +
		"after\x1b_Ga=T,f=100,i=7,c=8,r=4;" + b64 + "\x1b\\done"

	var textOut bytes.Buffer
	var cmds []imageCommand

	// Alimenta em pedaços pequenos de 7 bytes para testar fronteiras quebradas
	raw := []byte(stream)
	for i := 0; i < len(raw); i += 7 {
		end := i + 7
		if end > len(raw) {
			end = len(raw)
		}
		p.Feed(raw[i:end], func(b []byte) {
			textOut.Write(b)
		}, func(cmd imageCommand) {
			cmds = append(cmds, cmd)
		})
	}

	wantText := "hello \x1b]0;WindowTitle\x07world\nafterdone"
	if textOut.String() != wantText {
		t.Fatalf("texto divergente: got %q, want %q", textOut.String(), wantText)
	}

	if len(cmds) != 2 {
		t.Fatalf("esperava 2 comandos de imagem, obteve %d", len(cmds))
	}

	if cmds[0].Protocol != protoITerm2 || cmds[0].WidthSpec != "10" {
		t.Fatalf("cmd[0] inesperado: %+v", cmds[0])
	}
	if cmds[1].Protocol != protoKitty || cmds[1].ImageID != 7 || cmds[1].Cols != 8 || cmds[1].Rows != 4 {
		t.Fatalf("cmd[1] inesperado: %+v", cmds[1])
	}
}

func TestStreamParserKittyChunked(t *testing.T) {
	p := newStreamParser()
	pngBytes := makeTinyPNG(t, 8, 8)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	mid := len(b64) / 2

	seq := "\x1b_Ga=T,f=100,i=99,m=1;" + b64[:mid] + "\x1b\\" +
		"\x1b_Gm=0;" + b64[mid:] + "\x1b\\"

	var cmds []imageCommand
	p.Feed([]byte(seq), func([]byte) {}, func(cmd imageCommand) {
		cmds = append(cmds, cmd)
	})

	if len(cmds) != 1 {
		t.Fatalf("esperava 1 comando remontado, obteve %d", len(cmds))
	}
	if cmds[0].ImageID != 99 || string(cmds[0].Base64Data) != b64 {
		t.Fatalf("chunking Kitty falhou: id=%d len=%d wantLen=%d", cmds[0].ImageID, len(cmds[0].Base64Data), len(b64))
	}
}

func TestProcessDecodeJobDownscale(t *testing.T) {
	pngBytes := makeTinyPNG(t, 100, 80)
	res := processDecodeJob(decodeJob{
		placementID: 1,
		raw:         pngBytes,
		targetW:     20,
		targetH:     16,
	})
	if !res.ok {
		t.Fatalf("processDecodeJob falhou")
	}
	if res.pixelW != 20 || res.pixelH != 16 {
		t.Fatalf("dimensões esperadas 20x16, obteve %dx%d", res.pixelW, res.pixelH)
	}
	if len(res.pixels) != 20*16*4 {
		t.Fatalf("tamanho RGBA inesperado: %d", len(res.pixels))
	}
}

func newTestInstance(cols, rows int) (*Instance, *mockStream) {
	ms := &mockStream{}
	inst := &Instance{
		Session: ms,
		VT:      vt.New(cols, rows),
		Cols:    cols,
		Rows:    rows,
		rowBuf:  make([]resolvedCell, cols),
		parser:  newStreamParser(),
		imgMgr:  newImageManager(),
	}
	inst.attachVTCallbacks()
	inst.charW.Store(10)
	inst.charH.Store(20)
	return inst, ms
}

func TestImageCursorAdvanceAndClear(t *testing.T) {
	inst, _ := newTestInstance(80, 24)
	defer inst.imgMgr.close()

	// PNG de 100x100px -> com célula 10x20px ocupa 10 cols x 5 rows
	pngBytes := makeTinyPNG(t, 100, 100)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	seq := []byte("prompt$ \r\n\x1b]1337;File=inline=1:" + b64 + "\x07prompt2$ ")
	inst.parser.Feed(seq, inst.writeVT, inst.handleImageCommand)

	inst.VT.Lock()
	_, curY := inst.VT.Cursor()
	inst.VT.Unlock()

	inst.imgMgr.mu.Lock()
	if len(inst.imgMgr.images) != 1 {
		inst.imgMgr.mu.Unlock()
		t.Fatalf("esperava 1 imagem, obteve %d", len(inst.imgMgr.images))
	}
	img := inst.imgMgr.images[0]
	imgBottom := img.row + img.heightRows
	inst.imgMgr.mu.Unlock()

	if curY < imgBottom {
		t.Fatalf("cursor Y (%d) não avançou para após a imagem (imgBottom=%d)", curY, imgBottom)
	}

	// Testa clear fragmentado em pedaços de 2 bytes (\x1b[H\x1b[2J\x1b[3J)
	clearSeq := []byte("\x1b[H\x1b[2J\x1b[3J")
	for i := 0; i < len(clearSeq); i += 2 {
		end := i + 2
		if end > len(clearSeq) {
			end = len(clearSeq)
		}
		inst.parser.Feed(clearSeq[i:end], inst.writeVT, inst.handleImageCommand)
	}

	if inst.imgMgr.hasImages(false) {
		t.Fatalf("clear não removeu a imagem da tela")
	}

	// Testa Ctrl+L (\x1b[H\x1b[J) após nova imagem no fundo da tela
	inst.writeVT(bytes.Repeat([]byte("\r\n"), 22))
	inst.parser.Feed([]byte("\x1b]1337;File=inline=1:"+b64+"\x07"), inst.writeVT, inst.handleImageCommand)

	inst.VT.Lock()
	_, curY = inst.VT.Cursor()
	inst.VT.Unlock()
	inst.imgMgr.mu.Lock()
	img = inst.imgMgr.images[0]
	imgBottom = img.row + img.heightRows
	inst.imgMgr.mu.Unlock()

	if curY < imgBottom {
		t.Fatalf("cursor Y (%d) não ficou após a imagem no fundo (imgBottom=%d)", curY, imgBottom)
	}

	inst.parser.Feed([]byte("\x1b[H\x1b[J"), inst.writeVT, inst.handleImageCommand)
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("Ctrl+L (ESC[H ESC[J) não removeu a imagem da tela")
	}
}

func zlibCompress(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buf.Bytes()
}

func TestVTDispatchAPCOSCAndReset(t *testing.T) {
	inst, ms := newTestInstance(80, 24)
	defer inst.imgMgr.close()

	pngBytes := makeTinyPNG(t, 40, 40) // 4 cols x 2 rows
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	mid := len(b64) / 2

	// Feed directly through inst.writeVT (bypassing streamParser.Feed) so vt.Terminal handles APC/OSC/RIS.
	stream := "prompt$ \r\n" +
		"\x1b]1337;File=inline=1:" + b64 + "\x07" +
		"mid\r\n" +
		"\x1b_Ga=T,f=100,i=11,m=1;" + b64[:mid] + "\x1b\\" +
		"\x1b_Gm=0;" + b64[mid:] + "\x1b\\end"

	inst.writeVT([]byte(stream))

	if got := ms.WrittenString(); got != "\x1b_Gi=11;OK\x1b\\" {
		t.Fatalf("Kitty reply via VT OnAPC = %q, want %q", got, "\x1b_Gi=11;OK\x1b\\")
	}

	inst.imgMgr.mu.Lock()
	count := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if count != 2 {
		t.Fatalf("expected 2 images via VT callbacks, got %d", count)
	}

	inst.VT.Lock()
	_, curY := inst.VT.Cursor()
	inst.VT.Unlock()
	if curY < 5 {
		t.Fatalf("cursor Y (%d) did not advance past both images", curY)
	}

	// RIS (\x1bc) invokes VT.OnReset and clears all images.
	inst.writeVT([]byte("\x1bc"))
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("RIS did not clear images")
	}
}

func TestKittyQueryZlibTransmissionFormatsCropAndDelete(t *testing.T) {
	inst, ms := newTestInstance(80, 24)
	defer inst.imgMgr.close()

	// 1) Query (a=q): replies OK when q=0 or q=1, silent when q=2, no placement added.
	inst.writeVT([]byte("\x1b_Ga=q,i=31,s=1,v=1,t=d,f=24;AAAA\x1b\\"))
	inst.writeVT([]byte("\x1b_Ga=q,i=32,q=1,s=1,v=1,t=d,f=24;AAAA\x1b\\"))
	inst.writeVT([]byte("\x1b_Ga=q,i=33,q=2,s=1,v=1,t=d,f=24;AAAA\x1b\\"))
	wantReplies := "\x1b_Gi=31;OK\x1b\\\x1b_Gi=32;OK\x1b\\"
	if got := ms.WrittenString(); got != wantReplies {
		t.Fatalf("a=q replies = %q, want %q", got, wantReplies)
	}
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("a=q must not create placements")
	}
	ms.ResetWritten()

	// 2) Formats: f=32 (RGBA) and f=24 (RGB) with o=z zlib compression.
	rgbaRaw := make([]byte, 20*20*4)
	for i := 0; i < len(rgbaRaw); i += 4 {
		rgbaRaw[i], rgbaRaw[i+1], rgbaRaw[i+2], rgbaRaw[i+3] = 10, 20, 30, 255
	}
	b64ZRGBA := base64.StdEncoding.EncodeToString(zlibCompress(t, rgbaRaw))
	inst.writeVT([]byte("\x1b_Ga=T,f=32,s=20,v=20,o=z,i=10,C=1;" + b64ZRGBA + "\x1b\\"))

	rgbRaw := make([]byte, 10*20*3)
	for i := 0; i < len(rgbRaw); i += 3 {
		rgbRaw[i], rgbRaw[i+1], rgbRaw[i+2] = 200, 100, 50
	}
	b64RGB := base64.StdEncoding.EncodeToString(rgbRaw)
	inst.writeVT([]byte("\x1b_Ga=T,f=24,s=10,v=20,i=20,C=1;" + b64RGB + "\x1b\\"))

	// Verify RGB decode sets opaque alpha.
	resRGB := processDecodeJob(decodeJob{
		placementID: 99,
		raw:         rgbRaw,
		format:      24,
		srcW:        10,
		srcH:        20,
		targetW:     10,
		targetH:     20,
	})
	if !resRGB.ok || len(resRGB.pixels) != 10*20*4 || resRGB.pixels[0] != 200 || resRGB.pixels[3] != 255 {
		t.Fatalf("RGB decode failed: ok=%v len=%d px0=%v", resRGB.ok, len(resRGB.pixels), resRGB.pixels[:4])
	}

	// 3) Transmission t=f (keeps file) and t=t (deletes temp file) + o=z.
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "keep.png")
	pngBytes := makeTinyPNG(t, 40, 40)
	if err := os.WriteFile(filePath, pngBytes, 0o600); err != nil {
		t.Fatalf("write keep.png: %v", err)
	}
	b64PathF := base64.StdEncoding.EncodeToString([]byte(filePath))
	inst.writeVT([]byte("\x1b_Ga=T,f=100,t=f,i=30,C=1;" + b64PathF + "\x1b\\"))
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("t=f should preserve file, got stat err: %v", err)
	}

	tempPath := filepath.Join(tmpDir, "temp.zlib")
	if err := os.WriteFile(tempPath, zlibCompress(t, pngBytes), 0o600); err != nil {
		t.Fatalf("write temp.zlib: %v", err)
	}
	b64PathT := base64.StdEncoding.EncodeToString([]byte(tempPath))
	inst.writeVT([]byte("\x1b_Ga=t,f=100,t=t,o=z,i=40;" + b64PathT + "\x1b\\"))
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("t=t should remove temp file, stat err=%v", err)
	}

	// 4) Placements (p=) and Crop (x,y,w,h) on transmitted asset i=40 (40x40 -> crop 20x20 => 2x1 cells).
	inst.writeVT([]byte("\x1b[5;5H")) // cursor at col 4, row 4
	inst.writeVT([]byte("\x1b_Ga=p,i=40,p=1,x=0,y=0,w=20,h=20,C=1\x1b\\"))
	inst.writeVT([]byte("\x1b[10;10H")) // cursor at col 9, row 9
	inst.writeVT([]byte("\x1b_Ga=p,i=40,p=2,x=20,y=20,w=20,h=20,C=1\x1b\\"))
	// Replace p=1 on i=40 -> must not duplicate.
	inst.writeVT([]byte("\x1b_Ga=p,i=40,p=1,x=10,y=10,w=20,h=20,C=1\x1b\\"))

	inst.imgMgr.mu.Lock()
	var p1 *terminalImage
	for _, img := range inst.imgMgr.images {
		if img.kittyID == 40 && img.placementID == 1 {
			p1 = img
		}
	}
	totalBeforeDel := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if totalBeforeDel != 5 {
		t.Fatalf("expected 5 placements (i=10,20,30 + i=40 p=1,2), got %d", totalBeforeDel)
	}
	if p1 == nil || p1.widthCols != 2 || p1.heightRows != 1 {
		t.Fatalf("cropped placement p1 unexpected: %+v", p1)
	}

	// Verify crop pixel extraction in processDecodeJob.
	img4 := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img4.SetNRGBA(2, 3, color.NRGBA{R: 12, G: 34, B: 56, A: 255})
	var buf4 bytes.Buffer
	if err := png.Encode(&buf4, img4); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	cropRes := processDecodeJob(decodeJob{
		placementID: 1,
		raw:         buf4.Bytes(),
		cropX:       2,
		cropY:       3,
		cropW:       1,
		cropH:       1,
		targetW:     1,
		targetH:     1,
	})
	if !cropRes.ok || cropRes.pixelW != 1 || cropRes.pixelH != 1 ||
		cropRes.pixels[0] != 12 || cropRes.pixels[1] != 34 || cropRes.pixels[2] != 56 {
		t.Fatalf("crop decode mismatch: %+v", cropRes)
	}

	// 5) Deletion: d=p, d=c, d=i, d=a
	// d=p removes only i=40,p=1
	inst.writeVT([]byte("\x1b_Ga=d,d=p,i=40,p=1\x1b\\"))
	inst.imgMgr.mu.Lock()
	afterDP := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if afterDP != 4 {
		t.Fatalf("after d=p expected 4 placements, got %d", afterDP)
	}

	// d=c with cursor at (9, 9) intersects i=40,p=2 (col=9, row=9, 2x1).
	inst.writeVT([]byte("\x1b[10;10H\x1b_Ga=d,d=c\x1b\\"))
	inst.imgMgr.mu.Lock()
	afterDC := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if afterDC != 3 {
		t.Fatalf("after d=c expected 3 placements, got %d", afterDC)
	}

	// d=i removes i=20 only.
	inst.writeVT([]byte("\x1b_Ga=d,d=i,i=20\x1b\\"))
	inst.imgMgr.mu.Lock()
	afterDI := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if afterDI != 2 {
		t.Fatalf("after d=i expected 2 placements, got %d", afterDI)
	}

	// d=a removes all remaining placements.
	inst.writeVT([]byte("\x1b_Ga=d,d=a\x1b\\"))
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("after d=a expected no images left")
	}
}

func TestITerm2DimensionsAspectRatioAndFormats(t *testing.T) {
	inst, _ := newTestInstance(80, 24)
	defer inst.imgMgr.close()

	pngBytes := makeTinyPNG(t, 100, 100)
	b64PNG := base64.StdEncoding.EncodeToString(pngBytes)

	// inline=0 and non-File 1337 sequences must be ignored.
	inst.writeVT([]byte("\x1b]1337;File=inline=0;width=10:" + b64PNG + "\x07"))
	inst.writeVT([]byte("\x1b]1337;SetUserVar=foo=YmFy\x07"))
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("inline=0 or non-File OSC 1337 should be ignored")
	}

	// Dimension specs: cells, px, %, auto, preserveAspectRatio=1 vs 0.
	wCols, hRows := computePlacementGrid(imageCommand{
		Protocol:            protoITerm2,
		WidthSpec:           "20",
		HeightSpec:          "20",
		PreserveAspectRatio: true,
	}, 100, 100, 80, 24, 10, 20)
	if wCols != 20 || hRows != 10 {
		t.Fatalf("preserveAspectRatio=1 got %dx%d, want 20x10", wCols, hRows)
	}

	wCols, hRows = computePlacementGrid(imageCommand{
		Protocol:            protoITerm2,
		WidthSpec:           "20",
		HeightSpec:          "20",
		PreserveAspectRatio: false,
	}, 100, 100, 80, 24, 10, 20)
	if wCols != 20 || hRows != 20 {
		t.Fatalf("preserveAspectRatio=0 got %dx%d, want 20x20", wCols, hRows)
	}

	wCols, hRows = computePlacementGrid(imageCommand{
		Protocol:            protoITerm2,
		WidthSpec:           "100px",
		HeightSpec:          "auto",
		PreserveAspectRatio: true,
	}, 100, 100, 80, 24, 10, 20)
	if wCols != 10 || hRows != 5 {
		t.Fatalf("100px/auto got %dx%d, want 10x5", wCols, hRows)
	}

	wCols, hRows = computePlacementGrid(imageCommand{
		Protocol:            protoITerm2,
		WidthSpec:           "50%",
		HeightSpec:          "25%",
		PreserveAspectRatio: false,
	}, 100, 100, 80, 24, 10, 20)
	if wCols != 40 || hRows != 6 {
		t.Fatalf("50%%/25%% got %dx%d, want 40x6", wCols, hRows)
	}

	// JPEG and GIF support via OSC 1337 and processDecodeJob.
	srcImg := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			srcImg.SetRGBA(x, y, color.RGBA{R: 30, G: 180, B: 90, A: 255})
		}
	}

	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, srcImg, nil); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, srcImg, nil); err != nil {
		t.Fatalf("gif.Encode: %v", err)
	}

	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{name: "PNG", raw: pngBytes},
		{name: "JPEG", raw: jpgBuf.Bytes()},
		{name: "GIF", raw: gifBuf.Bytes()},
	} {
		res := processDecodeJob(decodeJob{placementID: 1, raw: tc.raw, targetW: 10, targetH: 10})
		if !res.ok || res.pixelW <= 0 || res.pixelH <= 0 {
			t.Fatalf("%s decode failed: %+v", tc.name, res)
		}
		b64 := base64.StdEncoding.EncodeToString(tc.raw)
		inst.writeVT([]byte("\x1b]1337;File=inline=1;width=4;height=auto:" + b64 + "\x07"))
	}

	inst.imgMgr.mu.Lock()
	gotImages := len(inst.imgMgr.images)
	inst.imgMgr.mu.Unlock()
	if gotImages != 3 {
		t.Fatalf("expected 3 inline images (PNG/JPEG/GIF), got %d", gotImages)
	}
}
