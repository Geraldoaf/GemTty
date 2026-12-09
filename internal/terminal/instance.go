package terminal

import (
	"bytes"
	"fmt"
	"gemtty/internal/session"
	"gemtty/internal/vt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type SearchMatch struct {
	AbsRow   int
	StartCol int
	EndCol   int
}

type CursorConfig struct {
	Style   string
	Blink   bool
	Focused bool
}

type resolvedCell struct {
	ch            rune
	fg            rl.Color
	bg            rl.Color
	underline     bool
	strikethrough bool
	bold          bool
	italic        bool
	wide          bool
}

type Instance struct {
	Session     session.Stream
	VT          *vt.Terminal
	Cols        int
	Rows        int
	charW       atomic.Int32
	charH       atomic.Int32
	lineBuilder strings.Builder
	rowBuf      []resolvedCell
	parser         *streamParser
	imgMgr         *imageManager
	glyphMgr       *glyphManager
	lastByteWasEsc bool
	exited         atomic.Bool
	passwordPrompt atomic.Bool
	promptTail     string
	selection      Selection

	scrollback   *Scrollback
	scrollOffset int

	searchMatches []SearchMatch
	searchCurrent int

	hoverLinkRow   int
	hoverLinkStart int
	hoverLinkEnd   int
	hoverLinkOn    bool

	cursorCfg CursorConfig
	bellAt    atomic.Int64
}

func NewInstance(sess session.Stream, cols, rows int) *Instance {
	inst := &Instance{
		Session:    sess,
		VT:         vt.New(cols, rows),
		Cols:       cols,
		Rows:       rows,
		rowBuf:     make([]resolvedCell, cols),
		parser:     newStreamParser(),
		imgMgr:     newImageManager(),
		glyphMgr:   newGlyphManager(),
		scrollback: NewScrollback(DefaultScrollbackCap),
		cursorCfg:  CursorConfig{Style: "block", Blink: true, Focused: true},
	}
	inst.attachVTCallbacks()
	inst.charW.Store(10)
	inst.charH.Store(20)

	go func() {
		defer inst.exited.Store(true)
		buf := make([]byte, 4096)
		for {
			n, err := inst.Session.Read(buf)
			if err != nil {
				return
			}
			inst.writeVT(buf[:n])
		}
	}()

	return inst
}

func (inst *Instance) attachVTCallbacks() {
	inst.VT.OnReply = func(b []byte) {
		if inst.Session != nil {
			_, _ = inst.Session.Write(b)
		}
	}
	inst.VT.OnAPC = func(body []byte) {
		if len(body) > 0 && body[0] == 'G' {
			inst.parser.handleKittyAPC(body[1:], inst.handleImageCommand)
			return
		}
		if bytes.HasPrefix(body, []byte("25a1;")) && inst.glyphMgr != nil {
			inst.glyphMgr.handleAPC(body, func(resp []byte) {
				if inst.Session != nil {
					_, _ = inst.Session.Write(resp)
				}
			})
		}
	}
	inst.VT.OnOSC = func(code int, payload string) {
		if code == 1337 && strings.HasPrefix(payload, "File=") {
			parseOSC1337File([]byte(payload[len("File="):]), inst.handleImageCommand)
		}
	}
	inst.VT.OnReset = func() {
		inst.parser.resetKittyChunk()
		inst.imgMgr.deleteAll()
		if inst.glyphMgr != nil {
			inst.glyphMgr.Clear()
		}
	}
	inst.VT.OnBell = func() {
		inst.bellAt.Store(time.Now().UnixMilli())
	}
}

func (inst *Instance) LastBellTime() time.Time {
	ms := inst.bellAt.Load()
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func (inst *Instance) Exited() bool {
	return inst.exited.Load()
}

func (inst *Instance) BracketedPaste() bool {
	inst.VT.Lock()
	mode := inst.VT.Mode()
	inst.VT.Unlock()
	return mode&vt.ModeBracketedPaste != 0
}

func (inst *Instance) MouseReporting() bool {
	inst.VT.Lock()
	mode := inst.VT.Mode()
	inst.VT.Unlock()
	return mode&(vt.ModeMouseButton|vt.ModeMouseMotion|vt.ModeMouseAny) != 0
}

func (inst *Instance) PasswordPromptActive() bool {
	return inst.passwordPrompt.Load()
}

func (inst *Instance) ClearPasswordPrompt() {
	inst.passwordPrompt.Store(false)
	inst.promptTail = ""
}

func (inst *Instance) SendMouseSGR(btn, col, row int, release bool) {
	if inst.Session == nil {
		return
	}
	suffix := 'M'
	if release {
		suffix = 'm'
	}
	_, _ = inst.Session.Write([]byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", btn, col+1, row+1, suffix)))
}

func (inst *Instance) SetCursorConfig(cfg CursorConfig) {
	inst.cursorCfg = cfg
}

func (inst *Instance) IsBusy() bool {
	if fp, ok := inst.Session.(interface{ ForegroundProcess() string }); ok {
		return fp.ForegroundProcess() != ""
	}
	return false
}

func (inst *Instance) Title() string {
	if fp, ok := inst.Session.(interface{ ForegroundProcess() string }); ok {
		if proc := fp.ForegroundProcess(); proc != "" {
			return proc
		}
	}

	inst.VT.Lock()
	t := strings.TrimSpace(inst.VT.Title())
	inst.VT.Unlock()
	if t != "" {
		if at := strings.IndexByte(t, '@'); at >= 0 {
			if colon := strings.IndexByte(t[at:], ':'); colon >= 0 {
				pathPart := strings.TrimSpace(t[at+colon+1:])
				if pathPart == "~" || pathPart == "" {
					return "~"
				}
				return filepath.Base(pathPart)
			}
		}
		return t
	}

	if wd := inst.WorkingDir(); wd != "" {
		if home, err := os.UserHomeDir(); err == nil && wd == home {
			return "~"
		}
		return filepath.Base(wd)
	}
	if inst.Session != nil {
		return inst.Session.Title()
	}
	return "Gemtty"
}

func (inst *Instance) SetCellSize(charWidth, charHeight int) {
	if charWidth > 0 {
		inst.charW.Store(int32(charWidth))
	}
	if charHeight > 0 {
		inst.charH.Store(int32(charHeight))
	}
}

func (inst *Instance) captureTopRowToScrollback() {
	if inst.scrollback == nil {
		return
	}
	inst.VT.Lock()
	cols, _ := inst.VT.Size()
	if cols <= 0 {
		inst.VT.Unlock()
		return
	}
	row := make([]scrollCell, cols)
	for x := 0; x < cols; x++ {
		c := inst.VT.Cell(x, 0)
		row[x] = scrollCell{
			Char: c.Char,
			FG:   c.FG,
			BG:   c.BG,
			Attr: c.Attr,
		}
	}
	inst.VT.Unlock()
	inst.scrollback.Push(row)
}

func (inst *Instance) writeVT(data []byte) {
	if len(data) == 0 {
		return
	}

	// Fast path when no string terminator (BEL, ESC \, RIS) can occur in data.
	if !inst.lastByteWasEsc && bytes.IndexAny(data, "\x07\x1b") < 0 {
		inst.writeVTChunk(data)
		return
	}

	start := 0
	prevEsc := inst.lastByteWasEsc
	for i, b := range data {
		flush := b == 0x07 || (prevEsc && (b == '\\' || b == 'c'))
		prevEsc = b == 0x1b
		if flush {
			inst.lastByteWasEsc = prevEsc
			inst.writeVTChunk(data[start : i+1])
			start = i + 1
		}
	}
	inst.lastByteWasEsc = prevEsc
	if start < len(data) {
		inst.writeVTChunk(data[start:])
	}
}

func (inst *Instance) writeVTChunk(data []byte) {
	if len(data) == 0 {
		return
	}

	tailSrc := data
	if len(tailSrc) > 160 {
		tailSrc = tailSrc[len(tailSrc)-160:]
	}
	inst.promptTail += strings.ToLower(string(tailSrc))
	if len(inst.promptTail) > 160 {
		inst.promptTail = inst.promptTail[len(inst.promptTail)-160:]
	}
	if strings.Contains(inst.promptTail, "[sudo]") ||
		strings.Contains(inst.promptTail, "password:") ||
		strings.Contains(inst.promptTail, "password for") ||
		strings.Contains(inst.promptTail, "senha:") ||
		strings.Contains(inst.promptTail, "senha para") ||
		strings.Contains(inst.promptTail, "passphrase") ||
		strings.Contains(inst.promptTail, "frase secreta") {
		inst.passwordPrompt.Store(true)
	}

	inst.VT.Lock()
	altBefore := inst.VT.Mode()&vt.ModeAltScreen != 0
	_, termRows := inst.VT.Size()
	inst.VT.Unlock()

	if !inst.imgMgr.hasImages(altBefore) {
		if !altBefore && bytes.IndexByte(data, '\n') >= 0 {
			pos := 0
			for pos < len(data) {
				nl := bytes.IndexByte(data[pos:], '\n')
				if nl < 0 {
					_, _ = inst.VT.Write(data[pos:])
					break
				}
				if nl > 0 {
					_, _ = inst.VT.Write(data[pos : pos+nl])
				}
				inst.VT.Lock()
				_, curY := inst.VT.Cursor()
				altNow := inst.VT.Mode()&vt.ModeAltScreen != 0
				_, rowsNow := inst.VT.Size()
				inst.VT.Unlock()
				if !altNow && curY >= rowsNow-1 {
					inst.captureTopRowToScrollback()
				}
				_, _ = inst.VT.Write([]byte{'\n'})
				pos += nl + 1
			}
		} else {
			_, _ = inst.VT.Write(data)
		}
		inst.VT.Lock()
		altAfter := inst.VT.Mode()&vt.ModeAltScreen != 0
		inst.VT.Unlock()
		if altBefore && !altAfter {
			inst.imgMgr.clearScreen(true)
		}
		return
	}

	pos := 0
	for pos < len(data) {
		idx := bytes.IndexAny(data[pos:], "\n\x1b")
		if idx < 0 {
			_, _ = inst.VT.Write(data[pos:])
			break
		}
		if idx > 0 {
			_, _ = inst.VT.Write(data[pos : pos+idx])
			pos += idx
		}

		if data[pos] == '\n' {
			inst.VT.Lock()
			_, beforeY := inst.VT.Cursor()
			altNow := inst.VT.Mode()&vt.ModeAltScreen != 0
			_, termRows = inst.VT.Size()
			inst.VT.Unlock()

			_, _ = inst.VT.Write([]byte{'\n'})

			inst.VT.Lock()
			_, afterY := inst.VT.Cursor()
			inst.VT.Unlock()

			if beforeY >= termRows-1 && afterY >= termRows-1 {
				inst.imgMgr.scrollUp(altNow, 1)
			}
			if !altNow && beforeY >= termRows-1 {
				inst.captureTopRowToScrollback()
			}
			pos++
			continue
		}

		// data[pos] == 0x1b (ESC)
		if pos+1 >= len(data) {
			_, _ = inst.VT.Write(data[pos : pos+1])
			pos++
			continue
		}

		next := data[pos+1]
		if next == 'c' {
			_, _ = inst.VT.Write(data[pos : pos+2])
			inst.VT.Lock()
			altNow := inst.VT.Mode()&vt.ModeAltScreen != 0
			inst.VT.Unlock()
			inst.imgMgr.clearScreen(altNow)
			pos += 2
			continue
		}

		if next == '[' {
			end := pos + 2
			for end < len(data) {
				b := data[end]
				end++
				if b >= 0x40 && b <= 0x7E {
					break
				}
			}
			seq := data[pos:end]
			_, _ = inst.VT.Write(seq)

			final := seq[len(seq)-1]
			if final == 'J' {
				params := string(seq[2 : len(seq)-1])
				inst.VT.Lock()
				_, curY := inst.VT.Cursor()
				altNow := inst.VT.Mode()&vt.ModeAltScreen != 0
				inst.VT.Unlock()

				switch params {
				case "", "0":
					inst.imgMgr.eraseBelow(altNow, curY)
				case "1":
					inst.imgMgr.eraseAbove(altNow, curY)
				case "2", "3":
					inst.imgMgr.clearScreen(altNow)
				}
			}
			pos = end
			continue
		}

		_, _ = inst.VT.Write(data[pos : pos+2])
		pos += 2
	}

	inst.VT.Lock()
	altAfter := inst.VT.Mode()&vt.ModeAltScreen != 0
	inst.VT.Unlock()
	if altBefore && !altAfter {
		inst.imgMgr.clearScreen(true)
	}
}

func readCommandPayload(cmd imageCommand) ([]byte, bool) {
	decoded, err := decodeBase64Payload(cmd.Base64Data)
	if err != nil || len(decoded) == 0 {
		return nil, false
	}

	var payload []byte
	if cmd.Protocol == protoKitty {
		switch cmd.Transmission {
		case 0, 'd':
			payload = decoded
		case 'f', 't':
			path := strings.TrimRight(string(decoded), "\x00")
			if path == "" {
				return nil, false
			}
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxImagePayloadBytes {
				return nil, false
			}
			data, err := os.ReadFile(path)
			if cmd.Transmission == 't' {
				_ = os.Remove(path)
			}
			if err != nil || len(data) == 0 {
				return nil, false
			}
			payload = data
		default:
			return nil, false
		}

		if cmd.Compression == 'z' {
			decompressed, err := decompressZlib(payload)
			if err != nil || len(decompressed) == 0 {
				return nil, false
			}
			payload = decompressed
		}
	} else {
		payload = decoded
	}

	return payload, true
}

func (inst *Instance) handleImageCommand(cmd imageCommand) {
	if cmd.Protocol == protoKitty && cmd.Action == 'q' {
		if (cmd.Quiet == 0 || cmd.Quiet == 1) && inst.Session != nil {
			_, _ = inst.Session.Write([]byte(fmt.Sprintf("\x1b_Gi=%d;OK\x1b\\", cmd.ImageID)))
		}
		return
	}

	if cmd.Protocol == protoKitty && cmd.Action == 'd' {
		switch cmd.DeleteTarget {
		case 0, 'a', 'A':
			inst.imgMgr.deleteByKittyID(0)
		case 'i', 'I':
			if cmd.PlacementID > 0 {
				inst.imgMgr.deleteByPlacement(cmd.ImageID, cmd.PlacementID, cmd.DeleteTarget == 'I')
			} else {
				inst.imgMgr.deleteByKittyID(cmd.ImageID)
			}
		case 'p', 'P':
			inst.imgMgr.deleteByPlacement(cmd.ImageID, cmd.PlacementID, cmd.DeleteTarget == 'P')
		case 'c', 'C':
			inst.VT.Lock()
			curX, curY := inst.VT.Cursor()
			altScreen := inst.VT.Mode()&vt.ModeAltScreen != 0
			inst.VT.Unlock()
			inst.imgMgr.deleteAtCursor(altScreen, curX, curY, cmd.DeleteTarget == 'C')
		default:
			inst.imgMgr.deleteByKittyID(0)
		}
		return
	}

	var raw []byte
	var srcW, srcH int

	if cmd.Protocol == protoKitty && cmd.Action == 'p' {
		asset, ok := inst.imgMgr.getAsset(cmd.ImageID)
		if !ok {
			return
		}
		raw = asset.raw
		cmd.Format = asset.format
		srcW = asset.srcW
		srcH = asset.srcH
	} else {
		payload, ok := readCommandPayload(cmd)
		if !ok {
			return
		}
		w, h, ok := probeImageDimensions(payload, cmd)
		if !ok {
			return
		}
		raw = payload
		srcW = w
		srcH = h

		if cmd.Protocol == protoKitty && cmd.ImageID > 0 {
			inst.imgMgr.saveAsset(cmd.ImageID, transmittedAsset{
				raw:    raw,
				format: cmd.Format,
				srcW:   srcW,
				srcH:   srcH,
			})
		}

		if cmd.Protocol == protoKitty && cmd.Action == 't' {
			if cmd.Quiet == 0 && cmd.ImageID > 0 && inst.Session != nil {
				_, _ = inst.Session.Write([]byte(fmt.Sprintf("\x1b_Gi=%d;OK\x1b\\", cmd.ImageID)))
			}
			return
		}
	}

	if _, _, ok := effectiveCropDims(cmd, srcW, srcH); !ok {
		return
	}

	inst.VT.Lock()
	curX, curY := inst.VT.Cursor()
	altScreen := inst.VT.Mode()&vt.ModeAltScreen != 0
	termCols, termRows := inst.VT.Size()
	inst.VT.Unlock()

	cellW := int(inst.charW.Load())
	cellH := int(inst.charH.Load())

	hRows, moveCursor := inst.imgMgr.addPlacement(
		cmd, raw, srcW, srcH,
		curX, curY,
		termCols, termRows,
		cellW, cellH,
		altScreen,
	)

	if moveCursor && hRows > 0 {
		inst.writeVT(bytes.Repeat([]byte("\r\n"), hRows))
	}

	if cmd.Protocol == protoKitty && cmd.Quiet == 0 && cmd.ImageID > 0 && inst.Session != nil {
		_, _ = inst.Session.Write([]byte(fmt.Sprintf("\x1b_Gi=%d;OK\x1b\\", cmd.ImageID)))
	}
}

func (inst *Instance) Resize(cols, rows int) {
	if cols < 5 {
		cols = 5
	}
	if rows < 2 {
		rows = 2
	}
	if cols == inst.Cols && rows == inst.Rows {
		return
	}
	inst.Cols = cols
	inst.Rows = rows
	if cap(inst.rowBuf) < cols {
		inst.rowBuf = make([]resolvedCell, cols)
	} else {
		inst.rowBuf = inst.rowBuf[:cols]
	}
	inst.VT.Resize(cols, rows)
	_ = inst.Session.Resize(rows, cols)
}

func (inst *Instance) Draw(fonts FontSet, fontSize, charWidth, charHeight int, offsetX, offsetY float32) {
	inst.SetCellSize(charWidth, charHeight)
	inst.imgMgr.syncAndUpload()
	if inst.glyphMgr != nil {
		inst.glyphMgr.syncAndUnload()
	}

	inst.VT.Lock()
	altScreen := inst.VT.Mode()&vt.ModeAltScreen != 0
	termRows := inst.Rows

	// Imagens com z < 0 ficam atrás do texto
	inst.imgMgr.drawLayer(altScreen, true, termRows, charWidth, charHeight, offsetX, offsetY)

	if cap(inst.rowBuf) < inst.Cols {
		inst.rowBuf = make([]resolvedCell, inst.Cols)
	}
	row := inst.rowBuf[:inst.Cols]

	for y := 0; y < inst.Rows; y++ {
		posY := offsetY + float32(y*charHeight)
		posYInt := int32(posY)

		bgStart := 0
		activeBG := DefaultBGColor

		for x := 0; x < inst.Cols; x++ {
			cell := inst.visibleCellLocked(x, y)
			fgColor := cell.FG
			if cell.Attr&vt.AttrBold != 0 && fgColor.IsIndexed() && fgColor.Index() < 8 {
				fgColor = vt.ColorIndexed(fgColor.Index() + 8)
			}
			fg := vtColorToRaylib(fgColor, false)
			bg := vtColorToRaylib(cell.BG, true)
			if cell.Attr&vt.AttrReverse != 0 {
				fg, bg = bg, fg
			}
			if cell.Attr&vt.AttrDim != 0 {
				fg.A = uint8(float32(fg.A) * 0.6)
			}

			ch := cell.Char
			if ch == 0 || cell.Attr&vt.AttrWideContinuation != 0 || cell.Attr&vt.AttrHidden != 0 {
				ch = ' '
			}

			row[x] = resolvedCell{
				ch:            ch,
				fg:            fg,
				bg:            bg,
				underline:     cell.Attr&vt.AttrUnderline != 0,
				strikethrough: cell.Attr&vt.AttrStrikethrough != 0,
				bold:          cell.Attr&vt.AttrBold != 0,
				italic:        cell.Attr&vt.AttrItalic != 0,
				wide:          cell.Attr&vt.AttrWide != 0,
			}

			if bg != activeBG {
				if activeBG != DefaultBGColor && x > bgStart {
					rl.DrawRectangle(
						int32(offsetX)+int32(bgStart*charWidth),
						posYInt,
						int32((x-bgStart)*charWidth),
						int32(charHeight),
						activeBG,
					)
				}
				bgStart = x
				activeBG = bg
			}
		}
		if activeBG != DefaultBGColor && inst.Cols > bgStart {
			rl.DrawRectangle(
				int32(offsetX)+int32(bgStart*charWidth),
				posYInt,
				int32((inst.Cols-bgStart)*charWidth),
				int32(charHeight),
				activeBG,
			)
		}

		x := 0
		for x < inst.Cols {
			fg := row[x].fg
			bold := row[x].bold
			italic := row[x].italic
			face, faceGlyphs, fauxBold := fonts.SelectWithGlyphs(bold, italic)
			startX := x
			inst.lineBuilder.Reset()
			hasFontGlyphs := false

			ulStart := -1
			for x < inst.Cols && row[x].fg == fg && row[x].bold == bold && row[x].italic == italic {
				ch := row[x].ch
				if isGlyphCodepoint(ch) && inst.glyphMgr != nil {
					if entry, ok := inst.glyphMgr.lookup(ch); ok {
						spanCols := 1
						if entry.width == 2 && x+1 < inst.Cols {
							nextCell := inst.visibleCellLocked(x+1, y)
							if (nextCell.Char == 0 || nextCell.Char == ' ') && nextCell.Attr&vt.AttrHidden == 0 {
								spanCols = 2
							}
						}
						if tex, texOK := inst.glyphMgr.getOrCreateTexture(ch, spanCols*charWidth, charHeight, fg); texOK {
							src := rl.NewRectangle(0, 0, float32(tex.Width), float32(tex.Height))
							dest := rl.NewRectangle(offsetX+float32(x*charWidth), posY, float32(spanCols*charWidth), float32(charHeight))
							rl.DrawTexturePro(tex, src, dest, rl.Vector2{}, 0, rl.White)
						}
						inst.lineBuilder.WriteByte(' ')
					} else {
						if ch != ' ' {
							hasFontGlyphs = true
						}
						inst.lineBuilder.WriteRune(ch)
					}
				} else if isProceduralGlyph(ch) {
					drawProceduralGlyph(ch, offsetX+float32(x*charWidth), posY, charWidth, charHeight, fg)
					inst.lineBuilder.WriteByte(' ')
				} else if ch != ' ' && (row[x].wide || !fonts.HasGlyph(faceGlyphs, ch)) {
					drawFont := face
					if fb, ok := fonts.FindFallback(ch); ok {
						drawFont = fb
					}
					rl.DrawTextCodepoint(drawFont, ch, rl.NewVector2(offsetX+float32(x*charWidth), posY), float32(fontSize), fg)
					if bold && fauxBold {
						rl.DrawTextCodepoint(drawFont, ch, rl.NewVector2(offsetX+float32(x*charWidth)+1, posY), float32(fontSize), fg)
					}
					inst.lineBuilder.WriteByte(' ')
				} else {
					if ch != ' ' {
						hasFontGlyphs = true
					}
					inst.lineBuilder.WriteRune(ch)
				}

				if row[x].underline {
					if ulStart == -1 {
						ulStart = x
					}
				} else if ulStart != -1 {
					rl.DrawRectangle(
						int32(offsetX)+int32(ulStart*charWidth),
						posYInt+int32(charHeight)-2,
						int32((x-ulStart)*charWidth),
						1,
						fg,
					)
					ulStart = -1
				}
				x++
			}
			if ulStart != -1 {
				rl.DrawRectangle(
					int32(offsetX)+int32(ulStart*charWidth),
					posYInt+int32(charHeight)-2,
					int32((x-ulStart)*charWidth),
					1,
					fg,
				)
			}

			if hasFontGlyphs {
				pos := rl.NewVector2(offsetX+float32(startX*charWidth), posY)
				rl.DrawTextEx(face, inst.lineBuilder.String(), pos, float32(fontSize), 0, fg)
				if bold && fauxBold {
					rl.DrawTextEx(face, inst.lineBuilder.String(), rl.NewVector2(pos.X+1, pos.Y), float32(fontSize), 0, fg)
				}
			}

			strikeStart := -1
			for sx := startX; sx < x; sx++ {
				if row[sx].strikethrough {
					if strikeStart == -1 {
						strikeStart = sx
					}
				} else if strikeStart != -1 {
					rl.DrawRectangle(
						int32(offsetX)+int32(strikeStart*charWidth),
						posYInt+int32(charHeight/2),
						int32((sx-strikeStart)*charWidth),
						1,
						fg,
					)
					strikeStart = -1
				}
			}
			if strikeStart != -1 {
				rl.DrawRectangle(
					int32(offsetX)+int32(strikeStart*charWidth),
					posYInt+int32(charHeight/2),
					int32((x-strikeStart)*charWidth),
					1,
					fg,
				)
			}
		}

		if len(inst.searchMatches) > 0 {
			absRow := inst.ScrollbackLen() - inst.scrollOffset + y
			for idx, m := range inst.searchMatches {
				if m.AbsRow != absRow {
					continue
				}
				c0 := max(0, m.StartCol)
				c1 := min(inst.Cols-1, m.EndCol)
				if c1 >= c0 {
					col := rl.NewColor(229, 192, 123, 95)
					if idx == inst.searchCurrent {
						col = rl.NewColor(224, 108, 117, 150)
					}
					rl.DrawRectangle(
						int32(offsetX)+int32(c0*charWidth),
						posYInt,
						int32((c1-c0+1)*charWidth),
						int32(charHeight),
						col,
					)
				}
			}
		}

		if inst.hoverLinkOn && inst.hoverLinkRow == y {
			c0 := max(0, inst.hoverLinkStart)
			c1 := min(inst.Cols-1, inst.hoverLinkEnd)
			if c1 >= c0 {
				rl.DrawRectangle(
					int32(offsetX)+int32(c0*charWidth),
					posYInt+int32(charHeight)-2,
					int32((c1-c0+1)*charWidth),
					1,
					rl.NewColor(97, 175, 239, 255),
				)
			}
		}

		if inst.selection.HasSelection() {
			selStart := -1
			for x := 0; x < inst.Cols; x++ {
				if inst.selection.Contains(x, y) {
					if selStart == -1 {
						selStart = x
					}
				} else if selStart != -1 {
					rl.DrawRectangle(
						int32(offsetX)+int32(selStart*charWidth),
						posYInt,
						int32((x-selStart)*charWidth),
						int32(charHeight),
						SelectionColor,
					)
					selStart = -1
				}
			}
			if selStart != -1 {
				rl.DrawRectangle(
					int32(offsetX)+int32(selStart*charWidth),
					posYInt,
					int32((inst.Cols-selStart)*charWidth),
					int32(charHeight),
					rl.NewColor(97, 175, 239, 100),
				)
			}
		}
	}

	cursorVisible := inst.VT.CursorVisible()
	curX, curY := inst.VT.Cursor()
	inst.VT.Unlock()

	// Imagens com z >= 0 ficam na camada frontal
	inst.imgMgr.drawLayer(altScreen, false, termRows, charWidth, charHeight, offsetX, offsetY)

	if cursorVisible && inst.scrollOffset == 0 {
		drawCursor := true
		if inst.cursorCfg.Focused && inst.cursorCfg.Blink {
			if int(rl.GetTime()*1000/530)%2 == 1 {
				drawCursor = false
			}
		}
		if drawCursor {
			cursorX := int32(offsetX) + int32(curX*charWidth)
			cursorY := int32(offsetY) + int32(curY*charHeight)
			cursorColor := CursorColor
			if !inst.cursorCfg.Focused {
				rl.DrawRectangleLines(cursorX, cursorY, int32(charWidth), int32(charHeight), cursorColor)
			} else {
				switch inst.cursorCfg.Style {
				case "bar":
					rl.DrawRectangle(cursorX, cursorY, 2, int32(charHeight), cursorColor)
				case "underline":
					rl.DrawRectangle(cursorX, cursorY+int32(charHeight)-2, int32(charWidth), 2, cursorColor)
				default:
					rl.DrawRectangle(cursorX, cursorY, int32(charWidth), int32(charHeight), cursorColor)
				}
			}
		}
	}

	if inst.scrollOffset > 0 && inst.ScrollbackLen() > 0 {
		totalH := float32(inst.Rows * charHeight)
		sbLen := float32(inst.ScrollbackLen())
		totalLines := sbLen + float32(inst.Rows)
		thumbH := totalH * (float32(inst.Rows) / totalLines)
		if thumbH < 18 {
			thumbH = 18
		}
		ratio := 1.0 - (float32(inst.scrollOffset) / sbLen)
		thumbY := offsetY + ratio*(totalH-thumbH)
		thumbX := offsetX + float32(inst.Cols*charWidth) - 4
		rl.DrawRectangleRounded(rl.NewRectangle(thumbX, thumbY, 3, thumbH), 0.5, 4, rl.NewColor(171, 178, 191, 140))
	}
}

func (inst *Instance) clampCell(col, row int) CellPos {
	if col < 0 {
		col = 0
	}
	if col >= inst.Cols && inst.Cols > 0 {
		col = inst.Cols - 1
	}
	if row < 0 {
		row = 0
	}
	if row >= inst.Rows && inst.Rows > 0 {
		row = inst.Rows - 1
	}
	return CellPos{Col: col, Row: row}
}

func (inst *Instance) StartSelection(col, row, clicks int) {
	pos := inst.clampCell(col, row)
	switch {
	case clicks >= 3:
		inst.selection = Selection{
			Active:   true,
			Dragging: true,
			Mode:     SelectionLine,
			Anchor:   CellPos{Col: 0, Row: pos.Row},
			End:      CellPos{Col: max(0, inst.Cols-1), Row: pos.Row},
		}
	case clicks == 2:
		inst.VT.Lock()
		rowRunes := make([]rune, inst.Cols)
		for x := 0; x < inst.Cols; x++ {
			rowRunes[x] = inst.visibleCellLocked(x, pos.Row).Char
		}
		inst.VT.Unlock()
		sCol, eCol := WordBounds(rowRunes, pos.Col)
		inst.selection = Selection{
			Active:   true,
			Dragging: true,
			Mode:     SelectionWord,
			Anchor:   CellPos{Col: sCol, Row: pos.Row},
			End:      CellPos{Col: eCol, Row: pos.Row},
		}
	default:
		inst.selection = Selection{
			Active:   true,
			Dragging: true,
			Mode:     SelectionChar,
			Anchor:   pos,
			End:      pos,
		}
	}
}

func (inst *Instance) UpdateSelection(col, row int) {
	if !inst.selection.Active || !inst.selection.Dragging {
		return
	}
	pos := inst.clampCell(col, row)
	switch inst.selection.Mode {
	case SelectionLine:
		if pos.Row >= inst.selection.Anchor.Row {
			inst.selection.Anchor.Col = 0
			inst.selection.End = CellPos{Col: max(0, inst.Cols-1), Row: pos.Row}
		} else {
			inst.selection.Anchor.Col = max(0, inst.Cols-1)
			inst.selection.End = CellPos{Col: 0, Row: pos.Row}
		}
	default:
		inst.selection.End = pos
	}
}

func (inst *Instance) FinishSelection() {
	if !inst.selection.Active {
		return
	}
	inst.selection.Dragging = false
	if inst.selection.Mode == SelectionChar && inst.selection.Anchor == inst.selection.End {
		inst.selection.Clear()
	}
}

func (inst *Instance) ClearSelection() {
	inst.selection.Clear()
}

func (inst *Instance) HasSelection() bool {
	return inst.selection.HasSelection()
}

func (inst *Instance) SelectedText() string {
	if !inst.selection.HasSelection() {
		return ""
	}
	inst.VT.Lock()
	defer inst.VT.Unlock()
	return inst.selection.ExtractText(inst.Cols, inst.Rows, func(col, row int) rune {
		return inst.visibleCellLocked(col, row).Char
	})
}

func (inst *Instance) ScrollLines(delta int) {
	if inst.scrollback == nil {
		return
	}
	inst.VT.Lock()
	altScreen := inst.VT.Mode()&vt.ModeAltScreen != 0
	inst.VT.Unlock()
	if altScreen {
		inst.scrollOffset = 0
		return
	}
	maxOff := inst.scrollback.Len()
	inst.scrollOffset += delta
	if inst.scrollOffset < 0 {
		inst.scrollOffset = 0
	}
	if inst.scrollOffset > maxOff {
		inst.scrollOffset = maxOff
	}
}

func (inst *Instance) ResetScroll() {
	inst.scrollOffset = 0
}

func (inst *Instance) ScrollOffset() int {
	return inst.scrollOffset
}

func (inst *Instance) ScrollbackLen() int {
	if inst.scrollback == nil {
		return 0
	}
	return inst.scrollback.Len()
}

func (inst *Instance) visibleCellLocked(x, y int) vt.Cell {
	sbLen := 0
	if inst.scrollback != nil {
		sbLen = inst.scrollback.Len()
	}
	absRow := sbLen - inst.scrollOffset + y
	if absRow < 0 {
		return vt.Cell{Char: ' ', FG: vt.ColorDefaultFG, BG: vt.ColorDefaultBG}
	}
	if absRow < sbLen {
		line := inst.scrollback.Line(absRow)
		if x >= 0 && x < len(line) {
			c := line[x]
			return vt.Cell{Char: c.Char, FG: c.FG, BG: c.BG, Attr: c.Attr}
		}
		return vt.Cell{Char: ' ', FG: vt.ColorDefaultFG, BG: vt.ColorDefaultBG}
	}
	vtY := absRow - sbLen
	if vtY >= 0 && vtY < inst.Rows {
		return inst.VT.Cell(x, vtY)
	}
	return vt.Cell{Char: ' ', FG: vt.ColorDefaultFG, BG: vt.ColorDefaultBG}
}

func (inst *Instance) FindMatches(query string) []SearchMatch {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	qRunes := []rune(q)
	qLen := len(qRunes)

	inst.VT.Lock()
	defer inst.VT.Unlock()

	sbLen := 0
	if inst.scrollback != nil {
		sbLen = inst.scrollback.Len()
	}
	totalRows := sbLen + inst.Rows
	var matches []SearchMatch

	for absRow := 0; absRow < totalRows; absRow++ {
		var rowRunes []rune
		if absRow < sbLen {
			line := inst.scrollback.Line(absRow)
			rowRunes = make([]rune, len(line))
			for i, c := range line {
				ch := c.Char
				if ch == 0 {
					ch = ' '
				}
				rowRunes[i] = ch
			}
		} else {
			vtY := absRow - sbLen
			rowRunes = make([]rune, inst.Cols)
			for x := 0; x < inst.Cols; x++ {
				ch := inst.VT.Cell(x, vtY).Char
				if ch == 0 {
					ch = ' '
				}
				rowRunes[x] = ch
			}
		}

		lowerLine := strings.ToLower(string(rowRunes))
		lowerRunes := []rune(lowerLine)
		for i := 0; i+qLen <= len(lowerRunes); i++ {
			if string(lowerRunes[i:i+qLen]) == q {
				matches = append(matches, SearchMatch{
					AbsRow:   absRow,
					StartCol: i,
					EndCol:   i + qLen - 1,
				})
			}
		}
	}
	return matches
}

func (inst *Instance) SetSearchHighlights(matches []SearchMatch, currentIdx int) {
	inst.searchMatches = matches
	inst.searchCurrent = currentIdx
}

func (inst *Instance) ScrollToAbsRow(absRow int) {
	sbLen := inst.ScrollbackLen()
	totalRows := sbLen + inst.Rows
	if absRow < 0 || absRow >= totalRows {
		return
	}
	targetOffset := sbLen - absRow + inst.Rows/2
	if targetOffset < 0 {
		targetOffset = 0
	}
	if targetOffset > sbLen {
		targetOffset = sbLen
	}
	inst.scrollOffset = targetOffset
}

func (inst *Instance) URLAt(col, row int) (string, int, int) {
	if col < 0 || col >= inst.Cols || row < 0 || row >= inst.Rows {
		return "", 0, 0
	}
	inst.VT.Lock()
	cell := inst.visibleCellLocked(col, row)
	if cell.LinkID != 0 {
		uri := inst.VT.HyperlinkURILocked(cell.LinkID)
		if uri != "" {
			startCol := col
			for startCol > 0 && inst.visibleCellLocked(startCol-1, row).LinkID == cell.LinkID {
				startCol--
			}
			endCol := col
			for endCol+1 < inst.Cols && inst.visibleCellLocked(endCol+1, row).LinkID == cell.LinkID {
				endCol++
			}
			inst.VT.Unlock()
			return uri, startCol, endCol
		}
	}
	rowRunes := make([]rune, inst.Cols)
	for x := 0; x < inst.Cols; x++ {
		ch := inst.visibleCellLocked(x, row).Char
		if ch == 0 {
			ch = ' '
		}
		rowRunes[x] = ch
	}
	inst.VT.Unlock()
	return FindURLAt(rowRunes, col)
}

func (inst *Instance) SetHoverLink(row, startCol, endCol int) {
	inst.hoverLinkOn = true
	inst.hoverLinkRow = row
	inst.hoverLinkStart = startCol
	inst.hoverLinkEnd = endCol
}

func (inst *Instance) ClearHoverLink() {
	inst.hoverLinkOn = false
}

func (inst *Instance) WorkingDir() string {
	if inst.Session == nil {
		return ""
	}
	return inst.Session.WorkingDir()
}

func (inst *Instance) Close() {
	_ = inst.Session.Close()
	inst.imgMgr.close()
	inst.imgMgr.unloadAll()
	if inst.glyphMgr != nil {
		inst.glyphMgr.UnloadAll()
	}
}
