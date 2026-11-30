package terminal

import (
	"bytes"
	"fmt"
	"gemtty/internal/session"
	"strings"
	"sync/atomic"

	rl "github.com/gen2brain/raylib-go/raylib"
	"github.com/hinshun/vt10x"
)

const (
	attrReverse   int16 = 1 << 0
	attrUnderline int16 = 1 << 1
)

type resolvedCell struct {
	ch        rune
	fg        rl.Color
	bg        rl.Color
	underline bool
}

type Instance struct {
	Session     session.Stream
	VT          vt10x.Terminal
	Cols        int
	Rows        int
	charW       atomic.Int32
	charH       atomic.Int32
	lineBuilder strings.Builder
	rowBuf      []resolvedCell
	parser      *streamParser
	imgMgr      *imageManager
}

func NewInstance(sess session.Stream, cols, rows int) *Instance {
	inst := &Instance{
		Session: sess,
		VT:      vt10x.New(vt10x.WithSize(cols, rows)),
		Cols:    cols,
		Rows:    rows,
		rowBuf:  make([]resolvedCell, cols),
		parser:  newStreamParser(),
		imgMgr:  newImageManager(),
	}
	inst.charW.Store(10)
	inst.charH.Store(20)

	go func() {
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

func (inst *Instance) SetCellSize(charWidth, charHeight int) {
	if charWidth > 0 {
		inst.charW.Store(int32(charWidth))
	}
	if charHeight > 0 {
		inst.charH.Store(int32(charHeight))
	}
}

func (inst *Instance) writeVT(data []byte) {
	if len(data) == 0 {
		return
	}

	inst.VT.Lock()
	altBefore := inst.VT.Mode()&vt10x.ModeAltScreen != 0
	_, termRows := inst.VT.Size()
	inst.VT.Unlock()

	if !inst.imgMgr.hasImages(altBefore) {
		_, _ = inst.VT.Write(data)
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
			cell := inst.VT.Cell(x, y)
			fg := vtColorToRaylib(cell.FG, false)
			bg := vtColorToRaylib(cell.BG, true)
			if cell.Mode&attrReverse != 0 {
				fg, bg = bg, fg
			}

			ch := cell.Char
			if ch == 0 {
				ch = ' '
			}

			row[x] = resolvedCell{
				ch:        ch,
				fg:        fg,
				bg:        bg,
				underline: cell.Mode&attrUnderline != 0,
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
		}
	}

	cursorVisible := inst.VT.CursorVisible()
	cursor := inst.VT.Cursor()
	inst.VT.Unlock()

	// Imagens com z >= 0 ficam na camada frontal
	inst.imgMgr.drawLayer(altScreen, false, termRows, charWidth, charHeight, offsetX, offsetY)

	if cursorVisible {
		cursorX := int32(offsetX) + int32(cursor.X*charWidth)
		cursorY := int32(offsetY) + int32(cursor.Y*charHeight)
		rl.DrawRectangle(cursorX, cursorY, int32(charWidth), int32(charHeight), rl.NewColor(80, 200, 120, 160))
	}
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
