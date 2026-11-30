package terminal

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/hinshun/vt10x"
)

type mockStream struct{}

func (m *mockStream) Read(p []byte) (int, error)  { return 0, nil }
func (m *mockStream) Write(p []byte) (int, error) { return len(p), nil }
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

func newTestInstance(cols, rows int) *Instance {
	inst := &Instance{
		Session: &mockStream{},
		VT:      vt10x.New(vt10x.WithSize(cols, rows)),
		Cols:    cols,
		Rows:    rows,
		rowBuf:  make([]resolvedCell, cols),
		parser:  newStreamParser(),
		imgMgr:  newImageManager(),
	}
	inst.charW.Store(10)
	inst.charH.Store(20)
	return inst
}

func TestImageCursorAdvanceAndClear(t *testing.T) {
	inst := newTestInstance(80, 24)
	defer inst.imgMgr.close()

	// PNG de 100x100px -> com célula 10x20px ocupa 10 cols x 5 rows
	pngBytes := makeTinyPNG(t, 100, 100)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	seq := []byte("prompt$ \r\n\x1b]1337;File=inline=1:" + b64 + "\x07prompt2$ ")
	inst.parser.Feed(seq, inst.writeVT, inst.handleImageCommand)

	inst.VT.Lock()
	cur := inst.VT.Cursor()
	inst.VT.Unlock()

	inst.imgMgr.mu.Lock()
	if len(inst.imgMgr.images) != 1 {
		inst.imgMgr.mu.Unlock()
		t.Fatalf("esperava 1 imagem, obteve %d", len(inst.imgMgr.images))
	}
	img := inst.imgMgr.images[0]
	imgBottom := img.row + img.heightRows
	inst.imgMgr.mu.Unlock()

	if cur.Y < imgBottom {
		t.Fatalf("cursor Y (%d) não avançou para após a imagem (imgBottom=%d)", cur.Y, imgBottom)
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
	cur = inst.VT.Cursor()
	inst.VT.Unlock()
	inst.imgMgr.mu.Lock()
	img = inst.imgMgr.images[0]
	imgBottom = img.row + img.heightRows
	inst.imgMgr.mu.Unlock()

	if cur.Y < imgBottom {
		t.Fatalf("cursor Y (%d) não ficou após a imagem no fundo (imgBottom=%d)", cur.Y, imgBottom)
	}

	inst.parser.Feed([]byte("\x1b[H\x1b[J"), inst.writeVT, inst.handleImageCommand)
	if inst.imgMgr.hasImages(false) {
		t.Fatalf("Ctrl+L (ESC[H ESC[J) não removeu a imagem da tela")
	}
}
