package vt

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// ModeFlag represents active terminal mode flags.
type ModeFlag uint32

const (
	ModeAltScreen ModeFlag = 1 << iota
	ModeAppCursor
	ModeBracketedPaste
	ModeMouseButton
	ModeMouseMotion
	ModeMouseAny
	ModeMouseSGR
	ModeSyncOutput
)

type charset uint8

const (
	charsetASCII charset = iota
	charsetDECSpecial
)

type penState struct {
	FG     Color
	BG     Color
	Attr   Attr
	LinkID uint32
}

func defaultPen() penState {
	return penState{
		FG: ColorDefaultFG,
		BG: ColorDefaultBG,
	}
}

type savedCursor struct {
	x           int
	y           int
	pendingWrap bool
	pen         penState
	originMode  bool
	autoWrap    bool
	g0          charset
	g1          charset
	gl          int
}

type screen struct {
	cells        []Cell
	cols         int
	rows         int
	curX         int
	curY         int
	pendingWrap  bool
	scrollTop    int
	scrollBottom int
	saved        savedCursor
}

func newScreen(cols, rows int) screen {
	s := screen{
		cols:         cols,
		rows:         rows,
		scrollTop:    0,
		scrollBottom: rows - 1,
		saved: savedCursor{
			pen:      defaultPen(),
			autoWrap: true,
		},
	}
	s.cells = make([]Cell, cols*rows)
	s.clearAll(ColorDefaultFG, ColorDefaultBG)
	return s
}

func (s *screen) clearAll(fg, bg Color) {
	blank := blankCell(fg, bg)
	for i := range s.cells {
		s.cells[i] = blank
	}
}

func (s *screen) clearRange(startIdx, endIdx int, fg, bg Color) {
	if startIdx < 0 {
		startIdx = 0
	}
	if endIdx > len(s.cells) {
		endIdx = len(s.cells)
	}
	blank := blankCell(fg, bg)
	for i := startIdx; i < endIdx; i++ {
		s.cells[i] = blank
	}
}

func (s *screen) resize(newCols, newRows int) {
	newCells := make([]Cell, newCols*newRows)
	blank := blankCell(ColorDefaultFG, ColorDefaultBG)
	for i := range newCells {
		newCells[i] = blank
	}

	copyRows := minInt(s.rows, newRows)
	copyCols := minInt(s.cols, newCols)
	for y := 0; y < copyRows; y++ {
		copy(newCells[y*newCols:y*newCols+copyCols], s.cells[y*s.cols:y*s.cols+copyCols])
		// Avoid leaving an orphaned wide-glyph left half at the right boundary.
		if copyCols > 0 && newCells[y*newCols+copyCols-1].Attr&AttrWide != 0 {
			newCells[y*newCols+copyCols-1] = blank
		}
	}

	s.cells = newCells
	s.cols = newCols
	s.rows = newRows
	s.curX = clampInt(s.curX, 0, newCols-1)
	s.curY = clampInt(s.curY, 0, newRows-1)
	s.pendingWrap = false
	s.scrollTop = 0
	s.scrollBottom = newRows - 1
	s.saved.x = clampInt(s.saved.x, 0, newCols-1)
	s.saved.y = clampInt(s.saved.y, 0, newRows-1)
}

type eventKind uint8

const (
	eventReply eventKind = iota
	eventClipboard
	eventAPC
	eventOSC
	eventReset
	eventBell
)

type terminalEvent struct {
	kind eventKind
	code int
	str  string
	data []byte
}

// Terminal is a thread-safe VT500-compatible terminal emulator.
type Terminal struct {
	mu sync.Mutex

	// OnReply is an optional callback invoked with terminal responses such as
	// DSR cursor position reports and DA device attributes.
	OnReply func([]byte)

	// OnClipboard is an optional callback invoked when OSC 52 sets clipboard data.
	OnClipboard func(selection string, data []byte)

	// OnAPC is an optional callback invoked when an APC sequence (ESC _ ... ESC \) completes.
	OnAPC func(body []byte)

	// OnOSC is an optional callback invoked for custom OSC sequences (such as OSC 1337).
	OnOSC func(code int, payload string)

	// OnReset is an optional callback invoked when RIS (ESC c) resets the terminal.
	OnReset func()

	// OnBell is an optional callback invoked when BEL (0x07) is received.
	OnBell func()

	cols int
	rows int

	primary screen
	alt     screen
	active  *screen

	pen           penState
	mode          ModeFlag
	cursorVisible bool
	autoWrap      bool
	originMode    bool
	insertMode    bool

	g0       charset
	g1       charset
	gl       int // 0 = G0, 1 = G1
	tabStops []bool

	title string
	cwd   string

	parser parser

	links      map[uint32]string
	linkByURI  map[string]uint32
	nextLinkID uint32

	pendingEvents []terminalEvent
}

// New creates a new Terminal with the given dimensions in columns and rows.
func New(cols, rows int) *Terminal {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	t := &Terminal{
		cols:   cols,
		rows:   rows,
		parser: newParser(),
	}
	t.resetState(true)
	return t
}

func (t *Terminal) resetState(clearTitleAndCWD bool) {
	t.primary = newScreen(t.cols, t.rows)
	t.alt = newScreen(t.cols, t.rows)
	t.active = &t.primary
	t.pen = defaultPen()
	t.mode = 0
	t.cursorVisible = true
	t.autoWrap = true
	t.originMode = false
	t.insertMode = false
	t.g0 = charsetASCII
	t.g1 = charsetASCII
	t.gl = 0
	t.resetTabStops()
	t.parser.reset()
	t.links = make(map[uint32]string)
	t.linkByURI = make(map[string]uint32)
	t.nextLinkID = 1
	if clearTitleAndCWD {
		t.title = ""
		t.cwd = ""
	}
}

func (t *Terminal) resetTabStops() {
	t.tabStops = make([]bool, t.cols)
	for i := 8; i < t.cols; i += 8 {
		t.tabStops[i] = true
	}
}

// HyperlinkURI returns the URI associated with an OSC 8 LinkID.
func (t *Terminal) HyperlinkURI(id uint32) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.HyperlinkURILocked(id)
}

// HyperlinkURILocked returns the URI associated with an OSC 8 LinkID.
// Caller must hold t.mu.
func (t *Terminal) HyperlinkURILocked(id uint32) string {
	if id == 0 || t.links == nil {
		return ""
	}
	return t.links[id]
}

// Lock acquires the terminal's mutex. Callers must hold the lock when reading
// screen state via Size, Cell, Cursor, CursorVisible, Title, CWD, or Mode.
func (t *Terminal) Lock() {
	t.mu.Lock()
}

// Unlock releases the terminal's mutex.
func (t *Terminal) Unlock() {
	t.mu.Unlock()
}

// Write parses and applies VT/ANSI byte stream p to the terminal.
// Write is thread-safe and invokes optional callbacks outside the lock.
func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.pendingEvents = t.pendingEvents[:0]

	t.parser.feed(p, t)

	var events []terminalEvent
	if len(t.pendingEvents) > 0 {
		events = append([]terminalEvent(nil), t.pendingEvents...)
		t.pendingEvents = t.pendingEvents[:0]
	}
	onReply := t.OnReply
	onClipboard := t.OnClipboard
	onAPC := t.OnAPC
	onOSC := t.OnOSC
	onReset := t.OnReset
	onBell := t.OnBell
	t.mu.Unlock()

	for _, ev := range events {
		switch ev.kind {
		case eventReply:
			if onReply != nil {
				onReply(ev.data)
			}
		case eventClipboard:
			if onClipboard != nil {
				onClipboard(ev.str, ev.data)
			}
		case eventAPC:
			if onAPC != nil {
				onAPC(ev.data)
			}
		case eventOSC:
			if onOSC != nil {
				onOSC(ev.code, ev.str)
			}
		case eventReset:
			if onReset != nil {
				onReset()
			}
		case eventBell:
			if onBell != nil {
				onBell()
			}
		}
	}

	return len(p), nil
}

// Resize resizes the terminal grid while preserving existing visible content.
// Resize is thread-safe.
func (t *Terminal) Resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if cols == t.cols && rows == t.rows {
		return
	}

	oldCols := t.cols
	t.primary.resize(cols, rows)
	t.alt.resize(cols, rows)

	newTabs := make([]bool, cols)
	copyCols := minInt(oldCols, cols)
	copy(newTabs[:copyCols], t.tabStops[:copyCols])
	for i := copyCols; i < cols; i++ {
		if i > 0 && i%8 == 0 {
			newTabs[i] = true
		}
	}
	t.tabStops = newTabs

	t.cols = cols
	t.rows = rows
}

// Size returns the current terminal width (cols) and height (rows).
// Caller must hold Lock().
func (t *Terminal) Size() (cols, rows int) {
	return t.cols, t.rows
}

// Cell returns the cell at column x, row y (0-based).
// Out-of-bounds coordinates return a default blank cell.
// Caller must hold Lock().
func (t *Terminal) Cell(x, y int) Cell {
	if x < 0 || x >= t.cols || y < 0 || y >= t.rows {
		return blankCell(ColorDefaultFG, ColorDefaultBG)
	}
	return t.active.cells[y*t.cols+x]
}

// Cursor returns the current 0-based cursor position (x, y).
// Caller must hold Lock().
func (t *Terminal) Cursor() (x, y int) {
	return t.active.curX, t.active.curY
}

// CursorVisible reports whether the cursor is currently visible (DECTCEM).
// Caller must hold Lock().
func (t *Terminal) CursorVisible() bool {
	return t.cursorVisible
}

// Title returns the window title set by OSC 0 or OSC 2.
// Caller must hold Lock().
func (t *Terminal) Title() string {
	return t.title
}

// CWD returns the current working directory set by OSC 7.
// Caller must hold Lock().
func (t *Terminal) CWD() string {
	return t.cwd
}

// Mode returns the active terminal mode flags.
// Caller must hold Lock().
func (t *Terminal) Mode() ModeFlag {
	return t.mode
}

func (t *Terminal) isAltScreen() bool {
	return t.active == &t.alt
}

func (t *Terminal) breakWideAt(x, y int) {
	if y < 0 || y >= t.rows || x < 0 || x >= t.cols {
		return
	}
	idx := y*t.cols + x
	c := t.active.cells[idx]
	blank := blankCell(ColorDefaultFG, c.BG)
	if c.Attr&AttrWide != 0 {
		t.active.cells[idx] = blank
		if x+1 < t.cols && t.active.cells[idx+1].Attr&AttrWideContinuation != 0 {
			t.active.cells[idx+1] = blankCell(ColorDefaultFG, t.active.cells[idx+1].BG)
		}
	} else if c.Attr&AttrWideContinuation != 0 {
		t.active.cells[idx] = blank
		if x-1 >= 0 && t.active.cells[idx-1].Attr&AttrWide != 0 {
			t.active.cells[idx-1] = blankCell(ColorDefaultFG, t.active.cells[idx-1].BG)
		}
	}
}

func (t *Terminal) activeCharset() charset {
	if t.gl == 1 {
		return t.g1
	}
	return t.g0
}

func mapDECSpecial(r rune) rune {
	switch r {
	case '_':
		return ' '
	case '`':
		return '◆'
	case 'a':
		return '▒'
	case 'b':
		return '␉'
	case 'c':
		return '␌'
	case 'd':
		return '␍'
	case 'e':
		return '␊'
	case 'f':
		return '°'
	case 'g':
		return '±'
	case 'h':
		return '␤'
	case 'i':
		return '␋'
	case 'j':
		return '┘'
	case 'k':
		return '┐'
	case 'l':
		return '┌'
	case 'm':
		return '└'
	case 'n':
		return '┼'
	case 'o':
		return '⎺'
	case 'p':
		return '⎻'
	case 'q':
		return '─'
	case 'r':
		return '⎼'
	case 's':
		return '⎽'
	case 't':
		return '├'
	case 'u':
		return '┤'
	case 'v':
		return '┴'
	case 'w':
		return '┬'
	case 'x':
		return '│'
	case 'y':
		return '≤'
	case 'z':
		return '≥'
	case '{':
		return 'π'
	case '|':
		return '≠'
	case '}':
		return '£'
	case '~':
		return '·'
	default:
		return r
	}
}

func (t *Terminal) print(r rune) {
	if t.activeCharset() == charsetDECSpecial && r >= '_' && r <= '~' {
		r = mapDECSpecial(r)
	}

	w := runeWidth(r)
	if w == 0 {
		return
	}

	if w == 2 && t.cols < 2 {
		w = 1
	}

	if t.active.pendingWrap {
		if t.autoWrap {
			t.active.curX = 0
			t.lineFeed()
		}
		t.active.pendingWrap = false
	}

	if w == 2 && t.active.curX == t.cols-1 {
		if t.autoWrap {
			t.breakWideAt(t.active.curX, t.active.curY)
			t.active.cells[t.active.curY*t.cols+t.active.curX] = blankCell(ColorDefaultFG, t.pen.BG)
			t.active.curX = 0
			t.lineFeed()
		} else {
			t.active.curX = t.cols - 2
		}
	}

	if t.insertMode {
		t.insertCells(t.active.curX, t.active.curY, w)
	}

	x, y := t.active.curX, t.active.curY
	t.breakWideAt(x, y)
	if w == 2 && x+1 < t.cols {
		t.breakWideAt(x+1, y)
	}

	attr := t.pen.Attr &^ (AttrWide | AttrWideContinuation)
	if w == 2 {
		t.active.cells[y*t.cols+x] = Cell{
			Char:   r,
			FG:     t.pen.FG,
			BG:     t.pen.BG,
			Attr:   attr | AttrWide,
			LinkID: t.pen.LinkID,
		}
		if x+1 < t.cols {
			t.active.cells[y*t.cols+x+1] = Cell{
				Char:   0,
				FG:     t.pen.FG,
				BG:     t.pen.BG,
				Attr:   attr | AttrWideContinuation,
				LinkID: t.pen.LinkID,
			}
		}
		if x+2 >= t.cols {
			t.active.curX = t.cols - 1
			t.active.pendingWrap = true
		} else {
			t.active.curX = x + 2
		}
	} else {
		t.active.cells[y*t.cols+x] = Cell{
			Char:   r,
			FG:     t.pen.FG,
			BG:     t.pen.BG,
			Attr:   attr,
			LinkID: t.pen.LinkID,
		}
		if x+1 >= t.cols {
			t.active.curX = t.cols - 1
			t.active.pendingWrap = true
		} else {
			t.active.curX = x + 1
		}
	}
}

func (t *Terminal) execute(b byte) {
	switch b {
	case '\a': // BEL
		if t.OnBell != nil {
			t.pendingEvents = append(t.pendingEvents, terminalEvent{kind: eventBell})
		}
	case '\b': // BS
		t.active.pendingWrap = false
		if t.active.curX > 0 {
			t.active.curX--
		}
	case '\t': // HT
		t.active.pendingWrap = false
		x := t.active.curX + 1
		for x < t.cols && !t.tabStops[x] {
			x++
		}
		if x >= t.cols {
			x = t.cols - 1
		}
		t.active.curX = x
	case '\n', '\v', '\f': // LF, VT, FF
		t.lineFeed()
	case '\r': // CR
		t.active.curX = 0
		t.active.pendingWrap = false
	case 0x0E: // SO (Shift Out -> G1)
		t.gl = 1
	case 0x0F: // SI (Shift In -> G0)
		t.gl = 0
	}
}

func (t *Terminal) lineFeed() {
	t.active.pendingWrap = false
	if t.active.curY == t.active.scrollBottom {
		t.scrollUp(t.active.scrollTop, t.active.scrollBottom, 1)
		return
	}
	if t.active.curY < t.rows-1 {
		t.active.curY++
	}
}

func (t *Terminal) reverseIndex() {
	t.active.pendingWrap = false
	if t.active.curY == t.active.scrollTop {
		t.scrollDown(t.active.scrollTop, t.active.scrollBottom, 1)
		return
	}
	if t.active.curY > 0 {
		t.active.curY--
	}
}

func (t *Terminal) scrollUp(top, bottom, n int) {
	if n <= 0 || top > bottom || top < 0 || bottom >= t.rows {
		return
	}
	height := bottom - top + 1
	if n >= height {
		t.active.clearRange(top*t.cols, (bottom+1)*t.cols, ColorDefaultFG, t.pen.BG)
		return
	}
	copy(
		t.active.cells[top*t.cols:(bottom-n+1)*t.cols],
		t.active.cells[(top+n)*t.cols:(bottom+1)*t.cols],
	)
	t.active.clearRange((bottom-n+1)*t.cols, (bottom+1)*t.cols, ColorDefaultFG, t.pen.BG)
}

func (t *Terminal) scrollDown(top, bottom, n int) {
	if n <= 0 || top > bottom || top < 0 || bottom >= t.rows {
		return
	}
	height := bottom - top + 1
	if n >= height {
		t.active.clearRange(top*t.cols, (bottom+1)*t.cols, ColorDefaultFG, t.pen.BG)
		return
	}
	copy(
		t.active.cells[(top+n)*t.cols:(bottom+1)*t.cols],
		t.active.cells[top*t.cols:(bottom-n+1)*t.cols],
	)
	t.active.clearRange(top*t.cols, (top+n)*t.cols, ColorDefaultFG, t.pen.BG)
}

func (t *Terminal) insertCells(x, y, n int) {
	if n <= 0 || x < 0 || x >= t.cols || y < 0 || y >= t.rows {
		return
	}
	t.breakWideAt(x, y)
	if n > t.cols-x {
		n = t.cols - x
	}
	rowStart := y * t.cols
	if x+n < t.cols {
		copy(t.active.cells[rowStart+x+n:rowStart+t.cols], t.active.cells[rowStart+x:rowStart+t.cols-n])
		// If shifting pushed a wide char's right half off the edge, clear the orphan left half.
		if t.active.cells[rowStart+t.cols-1].Attr&AttrWide != 0 {
			t.active.cells[rowStart+t.cols-1] = blankCell(ColorDefaultFG, t.pen.BG)
		}
	}
	t.active.clearRange(rowStart+x, rowStart+x+n, ColorDefaultFG, t.pen.BG)
}

func (t *Terminal) deleteCells(x, y, n int) {
	if n <= 0 || x < 0 || x >= t.cols || y < 0 || y >= t.rows {
		return
	}
	t.breakWideAt(x, y)
	if n > t.cols-x {
		n = t.cols - x
	}
	if x+n < t.cols {
		t.breakWideAt(x+n, y)
	}
	rowStart := y * t.cols
	if x+n < t.cols {
		copy(t.active.cells[rowStart+x:rowStart+t.cols-n], t.active.cells[rowStart+x+n:rowStart+t.cols])
	}
	t.active.clearRange(rowStart+t.cols-n, rowStart+t.cols, ColorDefaultFG, t.pen.BG)
}

func (t *Terminal) saveCursor() {
	t.active.saved = savedCursor{
		x:           t.active.curX,
		y:           t.active.curY,
		pendingWrap: t.active.pendingWrap,
		pen:         t.pen,
		originMode:  t.originMode,
		autoWrap:    t.autoWrap,
		g0:          t.g0,
		g1:          t.g1,
		gl:          t.gl,
	}
}

func (t *Terminal) restoreCursor() {
	sc := t.active.saved
	t.active.curX = clampInt(sc.x, 0, t.cols-1)
	t.active.curY = clampInt(sc.y, 0, t.rows-1)
	t.active.pendingWrap = sc.pendingWrap
	t.pen = sc.pen
	t.originMode = sc.originMode
	t.autoWrap = sc.autoWrap
	t.g0 = sc.g0
	t.g1 = sc.g1
	t.gl = sc.gl
}

func (t *Terminal) escDispatch(intermediates []byte, final byte) {
	if len(intermediates) == 0 {
		switch final {
		case '7': // DECSC
			t.saveCursor()
		case '8': // DECRC
			t.restoreCursor()
		case 'D': // IND
			t.lineFeed()
		case 'E': // NEL
			t.active.curX = 0
			t.lineFeed()
		case 'H': // HTS
			if t.active.curX >= 0 && t.active.curX < len(t.tabStops) {
				t.tabStops[t.active.curX] = true
			}
		case 'M': // RI
			t.reverseIndex()
		case 'c': // RIS
			t.resetState(false)
			if t.OnReset != nil {
				t.pendingEvents = append(t.pendingEvents, terminalEvent{kind: eventReset})
			}
		case '\\': // ST
			// String Terminator outside string state is a no-op.
		}
		return
	}

	if len(intermediates) == 1 {
		switch intermediates[0] {
		case '(':
			if final == '0' {
				t.g0 = charsetDECSpecial
			} else if final == 'B' {
				t.g0 = charsetASCII
			}
		case ')':
			if final == '0' {
				t.g1 = charsetDECSpecial
			} else if final == 'B' {
				t.g1 = charsetASCII
			}
		case '#':
			if final == '8' { // DECALN
				t.active.scrollTop = 0
				t.active.scrollBottom = t.rows - 1
				t.active.curX = 0
				t.active.curY = 0
				t.active.pendingWrap = false
				cell := Cell{Char: 'E', FG: ColorDefaultFG, BG: ColorDefaultBG}
				for i := range t.active.cells {
					t.active.cells[i] = cell
				}
			}
		}
	}
}

func csiParamAt(params []csiParam, idx, def int) int {
	if idx < 0 || idx >= len(params) {
		return def
	}
	return params[idx].value(def)
}

func (t *Terminal) csiDispatch(private byte, params []csiParam, intermediates []byte, final byte) {
	if private == '?' {
		t.handlePrivateCSI(params, final)
		return
	}
	if private == '>' {
		if final == 'c' && csiParamAt(params, 0, 0) == 0 && t.OnReply != nil {
			t.pendingEvents = append(t.pendingEvents, terminalEvent{
				kind: eventReply,
				data: []byte("\x1b[>0;10;1c"),
			})
		}
		return
	}
	if private != 0 {
		return
	}
	if len(intermediates) == 1 && intermediates[0] == '!' && final == 'p' {
		// DECSTR soft reset
		t.pen = defaultPen()
		t.originMode = false
		t.insertMode = false
		t.autoWrap = true
		t.cursorVisible = true
		t.active.scrollTop = 0
		t.active.scrollBottom = t.rows - 1
		t.active.pendingWrap = false
		return
	}
	if len(intermediates) > 0 {
		return
	}

	switch final {
	case 'A': // CUU
		n := maxInt(1, csiParamAt(params, 0, 1))
		minY := 0
		if t.active.curY >= t.active.scrollTop {
			minY = t.active.scrollTop
		}
		t.active.curY = maxInt(minY, t.active.curY-n)
		t.active.pendingWrap = false

	case 'B', 'e': // CUD, VPR
		n := maxInt(1, csiParamAt(params, 0, 1))
		maxY := t.rows - 1
		if t.active.curY <= t.active.scrollBottom {
			maxY = t.active.scrollBottom
		}
		t.active.curY = minInt(maxY, t.active.curY+n)
		t.active.pendingWrap = false

	case 'C', 'a': // CUF, HPR
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.active.curX = minInt(t.cols-1, t.active.curX+n)
		t.active.pendingWrap = false

	case 'D': // CUB
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.active.curX = maxInt(0, t.active.curX-n)
		t.active.pendingWrap = false

	case 'E': // CNL
		n := maxInt(1, csiParamAt(params, 0, 1))
		maxY := t.rows - 1
		if t.active.curY <= t.active.scrollBottom {
			maxY = t.active.scrollBottom
		}
		t.active.curY = minInt(maxY, t.active.curY+n)
		t.active.curX = 0
		t.active.pendingWrap = false

	case 'F': // CPL
		n := maxInt(1, csiParamAt(params, 0, 1))
		minY := 0
		if t.active.curY >= t.active.scrollTop {
			minY = t.active.scrollTop
		}
		t.active.curY = maxInt(minY, t.active.curY-n)
		t.active.curX = 0
		t.active.pendingWrap = false

	case 'G', '`': // CHA, HPA
		col := csiParamAt(params, 0, 1)
		if col < 1 {
			col = 1
		}
		t.active.curX = clampInt(col-1, 0, t.cols-1)
		t.active.pendingWrap = false

	case 'H', 'f': // CUP, HVP
		row := csiParamAt(params, 0, 1)
		col := csiParamAt(params, 1, 1)
		if row < 1 {
			row = 1
		}
		if col < 1 {
			col = 1
		}
		t.moveCursorTo(col-1, row-1)

	case 'd': // VPA
		row := csiParamAt(params, 0, 1)
		if row < 1 {
			row = 1
		}
		t.moveCursorTo(t.active.curX, row-1)

	case 'J': // ED
		t.eraseInDisplay(csiParamAt(params, 0, 0))

	case 'K': // EL
		t.eraseInLine(csiParamAt(params, 0, 0))

	case 'X': // ECH
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.eraseChars(n)

	case 'L': // IL
		n := maxInt(1, csiParamAt(params, 0, 1))
		if t.active.curY >= t.active.scrollTop && t.active.curY <= t.active.scrollBottom {
			t.scrollDown(t.active.curY, t.active.scrollBottom, n)
			t.active.curX = 0
			t.active.pendingWrap = false
		}

	case 'M': // DL
		n := maxInt(1, csiParamAt(params, 0, 1))
		if t.active.curY >= t.active.scrollTop && t.active.curY <= t.active.scrollBottom {
			t.scrollUp(t.active.curY, t.active.scrollBottom, n)
			t.active.curX = 0
			t.active.pendingWrap = false
		}

	case '@': // ICH
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.active.pendingWrap = false
		t.insertCells(t.active.curX, t.active.curY, n)

	case 'P': // DCH
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.active.pendingWrap = false
		t.deleteCells(t.active.curX, t.active.curY, n)

	case 'S': // SU
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.scrollUp(t.active.scrollTop, t.active.scrollBottom, n)

	case 'T': // SD
		n := maxInt(1, csiParamAt(params, 0, 1))
		t.scrollDown(t.active.scrollTop, t.active.scrollBottom, n)

	case 'r': // DECSTBM
		top := csiParamAt(params, 0, 1)
		bot := csiParamAt(params, 1, t.rows)
		if top < 1 {
			top = 1
		}
		if bot < 1 || bot > t.rows {
			bot = t.rows
		}
		if top < bot {
			t.active.scrollTop = top - 1
			t.active.scrollBottom = bot - 1
			t.moveCursorTo(0, 0)
		}

	case 's': // SCOSC (when no params)
		if len(params) == 0 {
			t.saveCursor()
		}

	case 'u': // SCORC (when no params)
		if len(params) == 0 {
			t.restoreCursor()
		}

	case 'g': // TBC
		switch csiParamAt(params, 0, 0) {
		case 0:
			if t.active.curX >= 0 && t.active.curX < len(t.tabStops) {
				t.tabStops[t.active.curX] = false
			}
		case 3:
			for i := range t.tabStops {
				t.tabStops[i] = false
			}
		}

	case 'h', 'l': // SM, RM (ANSI modes)
		set := final == 'h'
		for _, p := range params {
			if p.value(0) == 4 { // IRM
				t.insertMode = set
			}
		}

	case 'm': // SGR
		t.handleSGR(params)

	case 'n': // DSR
		switch csiParamAt(params, 0, 0) {
		case 5:
			if t.OnReply != nil {
				t.pendingEvents = append(t.pendingEvents, terminalEvent{
					kind: eventReply,
					data: []byte("\x1b[0n"),
				})
			}
		case 6:
			t.replyCursorPosition()
		}

	case 'c': // DA / DA2
		if csiParamAt(params, 0, 0) == 0 && t.OnReply != nil {
			reply := "\x1b[?62;22c"
			if private == '>' {
				reply = "\x1b[>0;10;1c"
			}
			t.pendingEvents = append(t.pendingEvents, terminalEvent{
				kind: eventReply,
				data: []byte(reply),
			})
		}

	case 'q': // XTVERSION
		if private == '>' && csiParamAt(params, 0, 0) == 0 && t.OnReply != nil {
			t.pendingEvents = append(t.pendingEvents, terminalEvent{
				kind: eventReply,
				data: []byte("\x1bP>|gemtty 1.0\x1b\\"),
			})
		}
	}
}

func (t *Terminal) moveCursorTo(x, y int) {
	t.active.curX = clampInt(x, 0, t.cols-1)
	if t.originMode {
		t.active.curY = clampInt(t.active.scrollTop+y, t.active.scrollTop, t.active.scrollBottom)
	} else {
		t.active.curY = clampInt(y, 0, t.rows-1)
	}
	t.active.pendingWrap = false
}

func (t *Terminal) replyCursorPosition() {
	if t.OnReply == nil {
		return
	}
	row := t.active.curY
	if t.originMode {
		row -= t.active.scrollTop
	}
	reply := fmt.Appendf(nil, "\x1b[%d;%dR", row+1, t.active.curX+1)
	t.pendingEvents = append(t.pendingEvents, terminalEvent{
		kind: eventReply,
		data: reply,
	})
}

func (t *Terminal) eraseInDisplay(mode int) {
	t.active.pendingWrap = false
	x, y := t.active.curX, t.active.curY
	switch mode {
	case 0: // Cursor to end
		t.breakWideAt(x, y)
		start := y*t.cols + x
		t.active.clearRange(start, len(t.active.cells), ColorDefaultFG, t.pen.BG)
	case 1: // Start to cursor inclusive
		t.breakWideAt(x, y)
		end := y*t.cols + x + 1
		t.active.clearRange(0, end, ColorDefaultFG, t.pen.BG)
	case 2, 3: // Entire screen
		t.active.clearAll(ColorDefaultFG, t.pen.BG)
	}
}

func (t *Terminal) eraseInLine(mode int) {
	t.active.pendingWrap = false
	x, y := t.active.curX, t.active.curY
	rowStart := y * t.cols
	switch mode {
	case 0: // Cursor to end of line
		t.breakWideAt(x, y)
		t.active.clearRange(rowStart+x, rowStart+t.cols, ColorDefaultFG, t.pen.BG)
	case 1: // Start of line to cursor inclusive
		t.breakWideAt(x, y)
		t.active.clearRange(rowStart, rowStart+x+1, ColorDefaultFG, t.pen.BG)
	case 2: // Entire line
		t.active.clearRange(rowStart, rowStart+t.cols, ColorDefaultFG, t.pen.BG)
	}
}

func (t *Terminal) eraseChars(n int) {
	t.active.pendingWrap = false
	x, y := t.active.curX, t.active.curY
	end := minInt(t.cols, x+n)
	if x >= end {
		return
	}
	t.breakWideAt(x, y)
	t.breakWideAt(end-1, y)
	rowStart := y * t.cols
	t.active.clearRange(rowStart+x, rowStart+end, ColorDefaultFG, t.pen.BG)
}

func (t *Terminal) handlePrivateCSI(params []csiParam, final byte) {
	if final == 'n' && csiParamAt(params, 0, 0) == 6 {
		t.replyCursorPosition()
		return
	}
	if final != 'h' && final != 'l' {
		return
	}
	set := final == 'h'
	for _, p := range params {
		code := p.value(0)
		switch code {
		case 1: // DECCKM
			t.setModeFlag(ModeAppCursor, set)
		case 6: // DECOM
			t.originMode = set
			t.moveCursorTo(0, 0)
		case 7: // DECAWM
			t.autoWrap = set
		case 25: // DECTCEM
			t.cursorVisible = set
		case 47: // AltScreen (no save/clear)
			t.switchAltScreen(set, false, false)
		case 1000:
			t.setModeFlag(ModeMouseButton, set)
		case 1002:
			t.setModeFlag(ModeMouseMotion, set)
		case 1003:
			t.setModeFlag(ModeMouseAny, set)
		case 1006:
			t.setModeFlag(ModeMouseSGR, set)
		case 1047: // AltScreen (clear alt)
			t.switchAltScreen(set, true, false)
		case 1048: // Save/Restore cursor
			if set {
				t.saveCursor()
			} else {
				t.restoreCursor()
			}
		case 1049: // AltScreen + save/restore cursor + clear alt
			t.switchAltScreen(set, true, true)
		case 2004: // Bracketed paste
			t.setModeFlag(ModeBracketedPaste, set)
		case 2026: // Synchronized output
			t.setModeFlag(ModeSyncOutput, set)
		}
	}
}

func (t *Terminal) setModeFlag(flag ModeFlag, set bool) {
	if set {
		t.mode |= flag
	} else {
		t.mode &^= flag
	}
}

func (t *Terminal) switchAltScreen(enter, clearAlt, saveRestore bool) {
	if enter {
		if t.isAltScreen() {
			return
		}
		if saveRestore {
			t.saveCursor()
		}
		t.active = &t.alt
		if clearAlt {
			t.alt.clearAll(ColorDefaultFG, ColorDefaultBG)
			t.alt.curX = 0
			t.alt.curY = 0
			t.alt.pendingWrap = false
			t.alt.scrollTop = 0
			t.alt.scrollBottom = t.rows - 1
		}
		t.mode |= ModeAltScreen
		return
	}

	if !t.isAltScreen() {
		return
	}
	if clearAlt {
		t.alt.clearAll(ColorDefaultFG, ColorDefaultBG)
	}
	t.active = &t.primary
	t.mode &^= ModeAltScreen
	if saveRestore {
		t.restoreCursor()
	}
}

func (t *Terminal) handleSGR(params []csiParam) {
	if len(params) == 0 {
		t.pen = defaultPen()
		return
	}

	for i := 0; i < len(params); i++ {
		p := params[i]
		code := p.value(0)

		// Handle colon subparameters if present (e.g. 4:3, 38:2::R:G:B, 38:5:N).
		if len(p.subs) > 1 {
			switch code {
			case 4:
				style := p.sub(1, 1)
				if style == 0 {
					t.pen.Attr &^= AttrUnderline
				} else {
					t.pen.Attr |= AttrUnderline
				}
			case 38:
				if c, ok := parseColonColor(p); ok {
					t.pen.FG = c
				}
			case 48:
				if c, ok := parseColonColor(p); ok {
					t.pen.BG = c
				}
			case 58:
				// Underline color with subparams: safely consumed.
			}
			continue
		}

		switch {
		case code == 0:
			t.pen = defaultPen()
		case code == 1:
			t.pen.Attr |= AttrBold
		case code == 2:
			t.pen.Attr |= AttrDim
		case code == 3:
			t.pen.Attr |= AttrItalic
		case code == 4:
			t.pen.Attr |= AttrUnderline
		case code == 5 || code == 6:
			t.pen.Attr |= AttrBlink
		case code == 7:
			t.pen.Attr |= AttrReverse
		case code == 8:
			t.pen.Attr |= AttrHidden
		case code == 9:
			t.pen.Attr |= AttrStrikethrough
		case code == 21:
			t.pen.Attr &^= AttrBold
		case code == 22:
			t.pen.Attr &^= AttrBold | AttrDim
		case code == 23:
			t.pen.Attr &^= AttrItalic
		case code == 24:
			t.pen.Attr &^= AttrUnderline
		case code == 25:
			t.pen.Attr &^= AttrBlink
		case code == 27:
			t.pen.Attr &^= AttrReverse
		case code == 28:
			t.pen.Attr &^= AttrHidden
		case code == 29:
			t.pen.Attr &^= AttrStrikethrough
		case code >= 30 && code <= 37:
			t.pen.FG = ColorIndexed(uint8(code - 30))
		case code == 38:
			if c, consumed := parseSemicolonColor(params, i); consumed > 0 {
				t.pen.FG = c
				i += consumed
			}
		case code == 39:
			t.pen.FG = ColorDefaultFG
		case code >= 40 && code <= 47:
			t.pen.BG = ColorIndexed(uint8(code - 40))
		case code == 48:
			if c, consumed := parseSemicolonColor(params, i); consumed > 0 {
				t.pen.BG = c
				i += consumed
			}
		case code == 49:
			t.pen.BG = ColorDefaultBG
		case code == 58:
			if _, consumed := parseSemicolonColor(params, i); consumed > 0 {
				i += consumed
			}
		case code >= 90 && code <= 97:
			t.pen.FG = ColorIndexed(uint8(8 + code - 90))
		case code >= 100 && code <= 107:
			t.pen.BG = ColorIndexed(uint8(8 + code - 100))
		}
	}
}

func parseColonColor(p csiParam) (Color, bool) {
	if len(p.subs) < 2 {
		return 0, false
	}
	kind := p.sub(1, -1)
	switch kind {
	case 5:
		if len(p.subs) >= 3 && p.subs[2].set {
			return ColorIndexed(clampU8(p.subs[2].val)), true
		}
	case 2:
		if len(p.subs) >= 6 {
			// 38:2:CS:R:G:B (standard ITU T.416, e.g. 38:2::R:G:B)
			return ColorRGB(
				clampU8(p.sub(3, 0)),
				clampU8(p.sub(4, 0)),
				clampU8(p.sub(5, 0)),
			), true
		}
		if len(p.subs) == 5 {
			// 38:2:R:G:B (colorspace omitted)
			return ColorRGB(
				clampU8(p.sub(2, 0)),
				clampU8(p.sub(3, 0)),
				clampU8(p.sub(4, 0)),
			), true
		}
	}
	return 0, false
}

func parseSemicolonColor(params []csiParam, idx int) (Color, int) {
	if idx+1 >= len(params) {
		return 0, 0
	}
	kind := params[idx+1].value(-1)
	switch kind {
	case 5:
		if idx+2 >= len(params) {
			return 0, 1
		}
		return ColorIndexed(clampU8(params[idx+2].value(0))), 2
	case 2:
		if idx+4 >= len(params) {
			return 0, 1
		}
		r := clampU8(params[idx+2].value(0))
		g := clampU8(params[idx+3].value(0))
		b := clampU8(params[idx+4].value(0))
		return ColorRGB(r, g, b), 4
	}
	return 0, 0
}

func (t *Terminal) oscDispatch(data []byte) {
	raw := string(data)
	sep := strings.IndexByte(raw, ';')
	if sep < 0 {
		return
	}
	code := raw[:sep]
	payload := raw[sep+1:]

	switch code {
	case "0", "2":
		t.title = payload
	case "7":
		if strings.HasPrefix(payload, "file://") {
			if u, err := url.Parse(payload); err == nil && u.Path != "" {
				t.cwd = u.Path
				return
			}
		}
		if payload != "" {
			t.cwd = payload
		}
	case "8":
		paramSep := strings.IndexByte(payload, ';')
		if paramSep < 0 {
			return
		}
		uri := payload[paramSep+1:]
		if uri == "" {
			t.pen.LinkID = 0
			return
		}
		if existing, ok := t.linkByURI[uri]; ok {
			t.pen.LinkID = existing
			return
		}
		if len(t.links) >= 4096 {
			return
		}
		id := t.nextLinkID
		t.nextLinkID++
		t.links[id] = uri
		t.linkByURI[uri] = id
		t.pen.LinkID = id
	case "52":
		selSep := strings.IndexByte(payload, ';')
		if selSep < 0 {
			return
		}
		sel := payload[:selSep]
		b64 := strings.TrimSpace(payload[selSep+1:])
		if b64 == "" || b64 == "?" {
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(b64)
		}
		if err == nil && t.OnClipboard != nil {
			t.pendingEvents = append(t.pendingEvents, terminalEvent{
				kind: eventClipboard,
				str:  sel,
				data: decoded,
			})
		}
	default:
		if t.OnOSC != nil {
			if codeNum, err := strconv.Atoi(code); err == nil && codeNum >= 0 {
				t.pendingEvents = append(t.pendingEvents, terminalEvent{
					kind: eventOSC,
					code: codeNum,
					str:  payload,
				})
			}
		}
	}
}

func (t *Terminal) apcDispatch(data []byte) {
	if t.OnAPC == nil {
		return
	}
	body := make([]byte, len(data))
	copy(body, data)
	t.pendingEvents = append(t.pendingEvents, terminalEvent{
		kind: eventAPC,
		data: body,
	})
}

func clampU8(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
