package terminal

import (
	"bytes"
	"fmt"
	"gemtty/internal/session"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	rl "github.com/gen2brain/raylib-go/raylib"
	"github.com/hinshun/vt10x"
)

const (
	attrReverse       int16 = 1 << 0
	attrUnderline     int16 = 1 << 1
	attrBold          int16 = 1 << 2
	attrDim           int16 = 1 << 3
	attrStrikethrough int16 = 1 << 5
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
}

type Instance struct {
	Session     session.Stream
	VT          vt10x.Terminal
	Cols        int
	Rows        int
	charW       atomic.Int32
	charH       atomic.Int32
	lineBuilder    strings.Builder
	rowBuf         []resolvedCell
	parser         *streamParser
	imgMgr         *imageManager
	exited         atomic.Bool
	bracketedPaste atomic.Bool
	mouseReporting atomic.Bool
	mouseSGR       atomic.Bool
	mouseMotion    atomic.Bool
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
}

func NewInstance(sess session.Stream, cols, rows int) *Instance {
	inst := &Instance{
		Session:    sess,
		VT:         vt10x.New(vt10x.WithSize(cols, rows)),
		Cols:       cols,
		Rows:       rows,
		rowBuf:     make([]resolvedCell, cols),
		parser:     newStreamParser(),
		imgMgr:     newImageManager(),
		scrollback: NewScrollback(DefaultScrollbackCap),
		cursorCfg:  CursorConfig{Style: "block", Blink: true, Focused: true},
	}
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
			inst.parser.Feed(buf[:n], inst.writeVT, inst.handleImageCommand)
		}
	}()

	return inst
}

func (inst *Instance) Exited() bool {
	return inst.exited.Load()
}

func (inst *Instance) BracketedPaste() bool {
	return inst.bracketedPaste.Load()
}

func (inst *Instance) MouseReporting() bool {
	return inst.mouseReporting.Load()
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

func (inst *Instance) updateTerminalModes(data []byte) {
	updateFlag := func(flag *atomic.Bool, enable, disable []byte) {
		idxEnable := bytes.LastIndex(data, enable)
		idxDisable := bytes.LastIndex(data, disable)
		if idxEnable >= 0 || idxDisable >= 0 {
			flag.Store(idxEnable > idxDisable)
		}
	}
	updateFlag(&inst.bracketedPaste, []byte("\x1b[?2004h"), []byte("\x1b[?2004l"))
	updateFlag(&inst.mouseSGR, []byte("\x1b[?1006h"), []byte("\x1b[?1006l"))

	if bytes.Contains(data, []byte("\x1b[?1000h")) || bytes.Contains(data, []byte("\x1b[?1002h")) || bytes.Contains(data, []byte("\x1b[?1003h")) {
		inst.mouseReporting.Store(true)
	}
	if bytes.Contains(data, []byte("\x1b[?1000l")) || bytes.Contains(data, []byte("\x1b[?1002l")) || bytes.Contains(data, []byte("\x1b[?1003l")) {
		inst.mouseReporting.Store(false)
	}
	if bytes.Contains(data, []byte("\x1b[?1002h")) || bytes.Contains(data, []byte("\x1b[?1003h")) {
		inst.mouseMotion.Store(true)
	}
	if bytes.Contains(data, []byte("\x1b[?1002l")) || bytes.Contains(data, []byte("\x1b[?1003l")) {
		inst.mouseMotion.Store(false)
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
			Mode: c.Mode,
		}
	}
	inst.VT.Unlock()
	inst.scrollback.Push(row)
}

func (inst *Instance) writeVT(data []byte) {
	if len(data) == 0 {
		return
	}

	inst.updateTerminalModes(data)
	inst.promptTail += strings.ToLower(string(data))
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
	altBefore := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
				curY := inst.VT.Cursor().Y
				altNow := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
		altAfter := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
			beforeY := inst.VT.Cursor().Y
			altNow := inst.VT.Mode()&vt10x.ModeAltScreen != 0
			_, termRows = inst.VT.Size()
			inst.VT.Unlock()

			_, _ = inst.VT.Write([]byte{'\n'})

			inst.VT.Lock()
			afterY := inst.VT.Cursor().Y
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
			altNow := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
				curY := inst.VT.Cursor().Y
				altNow := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
	altAfter := inst.VT.Mode()&vt10x.ModeAltScreen != 0
	inst.VT.Unlock()
	if altBefore && !altAfter {
		inst.imgMgr.clearScreen(true)
	}
}

func (inst *Instance) handleImageCommand(cmd imageCommand) {
	if cmd.Protocol == protoKitty && cmd.Action == 'd' {
		if cmd.DeleteTarget == 'i' {
			inst.imgMgr.deleteByKittyID(cmd.ImageID)
		} else {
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
		decoded, err := decodeBase64Payload(cmd.Base64Data)
		if err != nil || len(decoded) == 0 {
			return
		}
		w, h, ok := probeImageDimensions(decoded, cmd)
		if !ok {
			return
		}
		raw = decoded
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
			if cmd.Quiet == 0 && cmd.ImageID > 0 {
				_, _ = inst.Session.Write([]byte(fmt.Sprintf("\x1b_Gi=%d;OK\x1b\\", cmd.ImageID)))
			}
			return
		}
	}

	inst.VT.Lock()
	cur := inst.VT.Cursor()
	altScreen := inst.VT.Mode()&vt10x.ModeAltScreen != 0
	termCols, termRows := inst.VT.Size()
	inst.VT.Unlock()

	cellW := int(inst.charW.Load())
	cellH := int(inst.charH.Load())

	hRows, moveCursor := inst.imgMgr.addPlacement(
		cmd, raw, srcW, srcH,
		cur.X, cur.Y,
		termCols, termRows,
		cellW, cellH,
		altScreen,
	)

	if moveCursor && hRows > 0 {
		inst.writeVT(bytes.Repeat([]byte("\r\n"), hRows))
	}

	if cmd.Protocol == protoKitty && cmd.Quiet == 0 && cmd.ImageID > 0 {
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

func (inst *Instance) Draw(font rl.Font, fontSize, charWidth, charHeight int, offsetX, offsetY float32) {
	inst.SetCellSize(charWidth, charHeight)
	inst.imgMgr.syncAndUpload()

	inst.VT.Lock()
	altScreen := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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
			if cell.Mode&attrBold != 0 && fgColor < 8 {
				fgColor += 8
			}
			fg := vtColorToRaylib(fgColor, false)
			bg := vtColorToRaylib(cell.BG, true)
			if cell.Mode&attrReverse != 0 {
				fg, bg = bg, fg
			}
			if cell.Mode&attrDim != 0 {
				fg.A = uint8(float32(fg.A) * 0.6)
			}

			ch := cell.Char
			if ch == 0 {
				ch = ' '
			}

			row[x] = resolvedCell{
				ch:            ch,
				fg:            fg,
				bg:            bg,
				underline:     cell.Mode&attrUnderline != 0,
				strikethrough: cell.Mode&attrStrikethrough != 0,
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
			startX := x
			inst.lineBuilder.Reset()
			hasFontGlyphs := false

			ulStart := -1
			for x < inst.Cols && row[x].fg == fg {
				ch := row[x].ch
				if isProceduralGlyph(ch) {
					drawProceduralGlyph(ch, offsetX+float32(x*charWidth), posY, charWidth, charHeight, fg)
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
				rl.DrawTextEx(font, inst.lineBuilder.String(), pos, float32(fontSize), 0, fg)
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
	cursor := inst.VT.Cursor()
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
			cursorX := int32(offsetX) + int32(cursor.X*charWidth)
			cursorY := int32(offsetY) + int32(cursor.Y*charHeight)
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
	altScreen := inst.VT.Mode()&vt10x.ModeAltScreen != 0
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

func (inst *Instance) visibleCellLocked(x, y int) vt10x.Glyph {
	sbLen := 0
	if inst.scrollback != nil {
		sbLen = inst.scrollback.Len()
	}
	absRow := sbLen - inst.scrollOffset + y
	if absRow < 0 {
		return vt10x.Glyph{Char: ' ', FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}
	}
	if absRow < sbLen {
		line := inst.scrollback.Line(absRow)
		if x >= 0 && x < len(line) {
			c := line[x]
			return vt10x.Glyph{Char: c.Char, FG: c.FG, BG: c.BG, Mode: c.Mode}
		}
		return vt10x.Glyph{Char: ' ', FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}
	}
	vtY := absRow - sbLen
	if vtY >= 0 && vtY < inst.Rows {
		return inst.VT.Cell(x, vtY)
	}
	return vt10x.Glyph{Char: ' ', FG: vt10x.DefaultFG, BG: vt10x.DefaultBG}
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
}
