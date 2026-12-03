package vt

import "unicode/utf8"

type parserState uint8

const (
	stateGround parserState = iota
	stateEscape
	stateEscapeIntermediate
	stateCSIEntry
	stateCSIParam
	stateCSIIntermediate
	stateCSIIgnore
	stateOSCString
	stateOSCEsc
	stateAPCString
	stateAPCEsc
	stateIgnoreString
	stateIgnoreEsc
)

const (
	maxCSIParams    = 32
	maxCSISubParams = 16
	maxIntermBytes  = 4
	maxOSCBytes     = 32 << 20 // 32 MiB cap for OSC payloads (e.g. OSC 52, OSC 1337)
	maxAPCBytes     = 4 << 20  // 4 MiB cap for APC payloads (e.g. Kitty graphics)
	maxParamValue   = 1 << 24
)

type subParam struct {
	val int
	set bool
}

type csiParam struct {
	subs []subParam
}

func (p csiParam) value(def int) int {
	if len(p.subs) == 0 || !p.subs[0].set {
		return def
	}
	return p.subs[0].val
}

func (p csiParam) sub(idx, def int) int {
	if idx < 0 || idx >= len(p.subs) || !p.subs[idx].set {
		return def
	}
	return p.subs[idx].val
}

type parserHandler interface {
	print(r rune)
	execute(b byte)
	escDispatch(intermediates []byte, final byte)
	csiDispatch(private byte, params []csiParam, intermediates []byte, final byte)
	oscDispatch(data []byte)
	apcDispatch(data []byte)
}

type parser struct {
	state parserState

	// UTF-8 multi-byte accumulator
	utf8Buf  [4]byte
	utf8Len  int
	utf8Need int

	// Escape / CSI intermediate bytes
	interm    [maxIntermBytes]byte
	intermLen int

	// CSI state
	csiPrivate   byte
	csiParams    []csiParam
	curSubs      []subParam
	curVal       int
	curValSet    bool
	hasCurParam  bool
	pendingParam bool

	// OSC / APC buffers
	oscBuf []byte
	apcBuf []byte
}

func newParser() parser {
	return parser{
		state:     stateGround,
		csiParams: make([]csiParam, 0, 8),
		curSubs:   make([]subParam, 0, 8),
		oscBuf:    make([]byte, 0, 256),
		apcBuf:    make([]byte, 0, 256),
	}
}

func (p *parser) reset() {
	p.state = stateGround
	p.utf8Len = 0
	p.utf8Need = 0
	p.intermLen = 0
	p.csiPrivate = 0
	p.csiParams = p.csiParams[:0]
	p.curSubs = p.curSubs[:0]
	p.curVal = 0
	p.curValSet = false
	p.hasCurParam = false
	p.pendingParam = false
	p.oscBuf = p.oscBuf[:0]
	p.apcBuf = p.apcBuf[:0]
}

func (p *parser) feed(data []byte, h parserHandler) {
	for _, b := range data {
		p.step(b, h)
	}
}

func (p *parser) step(b byte, h parserHandler) {
	// Anywhere transitions for CAN, SUB, ESC (except string states handle ESC for ST).
	if p.state != stateOSCString && p.state != stateOSCEsc &&
		p.state != stateAPCString && p.state != stateAPCEsc &&
		p.state != stateIgnoreString && p.state != stateIgnoreEsc {
		switch b {
		case 0x18, 0x1A: // CAN, SUB
			p.flushIncompleteUTF8(h)
			p.state = stateGround
			return
		case 0x1B: // ESC
			p.flushIncompleteUTF8(h)
			p.enterEscape()
			return
		}
	}

	switch p.state {
	case stateGround:
		p.stepGround(b, h)
	case stateEscape:
		p.stepEscape(b, h)
	case stateEscapeIntermediate:
		p.stepEscapeIntermediate(b, h)
	case stateCSIEntry:
		p.stepCSIEntry(b, h)
	case stateCSIParam:
		p.stepCSIParam(b, h)
	case stateCSIIntermediate:
		p.stepCSIIntermediate(b, h)
	case stateCSIIgnore:
		p.stepCSIIgnore(b, h)
	case stateOSCString:
		p.stepOSCString(b, h)
	case stateOSCEsc:
		p.stepOSCEsc(b, h)
	case stateAPCString:
		p.stepAPCString(b, h)
	case stateAPCEsc:
		p.stepAPCEsc(b, h)
	case stateIgnoreString:
		p.stepIgnoreString(b)
	case stateIgnoreEsc:
		p.stepIgnoreEsc(b, h)
	}
}

func (p *parser) flushIncompleteUTF8(h parserHandler) {
	if p.utf8Need > 0 {
		p.utf8Len = 0
		p.utf8Need = 0
		h.print(utf8.RuneError)
	}
}

func (p *parser) stepGround(b byte, h parserHandler) {
	if p.utf8Need > 0 {
		if b&0xC0 == 0x80 {
			p.utf8Buf[p.utf8Len] = b
			p.utf8Len++
			if p.utf8Len == p.utf8Need {
				r, _ := utf8.DecodeRune(p.utf8Buf[:p.utf8Len])
				p.utf8Len = 0
				p.utf8Need = 0
				h.print(r)
			}
			return
		}
		// Unexpected non-continuation byte aborts incomplete UTF-8 sequence.
		p.flushIncompleteUTF8(h)
	}

	if b < 0x20 {
		h.execute(b)
		return
	}
	if b <= 0x7E {
		h.print(rune(b))
		return
	}
	if b == 0x7F {
		return
	}

	// UTF-8 leading byte
	switch {
	case b >= 0xC2 && b <= 0xDF:
		p.utf8Buf[0] = b
		p.utf8Len = 1
		p.utf8Need = 2
	case b >= 0xE0 && b <= 0xEF:
		p.utf8Buf[0] = b
		p.utf8Len = 1
		p.utf8Need = 3
	case b >= 0xF0 && b <= 0xF4:
		p.utf8Buf[0] = b
		p.utf8Len = 1
		p.utf8Need = 4
	default:
		h.print(utf8.RuneError)
	}
}

func (p *parser) enterEscape() {
	p.state = stateEscape
	p.intermLen = 0
}

func (p *parser) collectInterm(b byte) {
	if p.intermLen < maxIntermBytes {
		p.interm[p.intermLen] = b
		p.intermLen++
	}
}

func (p *parser) stepEscape(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	if b >= 0x20 && b <= 0x2F {
		p.collectInterm(b)
		p.state = stateEscapeIntermediate
		return
	}
	if b == 0x7F {
		return
	}
	switch b {
	case '[': // CSI
		p.enterCSI()
	case ']': // OSC
		p.state = stateOSCString
		p.oscBuf = p.oscBuf[:0]
	case '_': // APC
		p.state = stateAPCString
		p.apcBuf = p.apcBuf[:0]
	case 'P', 'X', '^': // DCS, SOS, PM
		p.state = stateIgnoreString
	default:
		if b >= 0x30 && b <= 0x7E {
			h.escDispatch(p.interm[:p.intermLen], b)
			p.state = stateGround
		} else {
			p.state = stateGround
		}
	}
}

func (p *parser) stepEscapeIntermediate(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	if b >= 0x20 && b <= 0x2F {
		p.collectInterm(b)
		return
	}
	if b >= 0x30 && b <= 0x7E {
		h.escDispatch(p.interm[:p.intermLen], b)
		p.state = stateGround
		return
	}
	if b == 0x7F {
		return
	}
	p.state = stateGround
}

func (p *parser) enterCSI() {
	p.state = stateCSIEntry
	p.intermLen = 0
	p.csiPrivate = 0
	p.csiParams = p.csiParams[:0]
	p.curSubs = p.curSubs[:0]
	p.curVal = 0
	p.curValSet = false
	p.hasCurParam = false
	p.pendingParam = false
}

func (p *parser) finishSubParam() {
	if len(p.curSubs) < maxCSISubParams {
		p.curSubs = append(p.curSubs, subParam{val: p.curVal, set: p.curValSet})
	}
	p.curVal = 0
	p.curValSet = false
}

func (p *parser) finishParam() {
	p.finishSubParam()
	if len(p.csiParams) < maxCSIParams {
		subs := make([]subParam, len(p.curSubs))
		copy(subs, p.curSubs)
		p.csiParams = append(p.csiParams, csiParam{subs: subs})
	}
	p.curSubs = p.curSubs[:0]
	p.hasCurParam = false
}

func (p *parser) stepCSIEntry(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	if b >= 0x3C && b <= 0x3F {
		p.csiPrivate = b
		p.state = stateCSIParam
		return
	}
	if b >= 0x30 && b <= 0x3B {
		p.state = stateCSIParam
		p.stepCSIParam(b, h)
		return
	}
	if b >= 0x20 && b <= 0x2F {
		p.collectInterm(b)
		p.state = stateCSIIntermediate
		return
	}
	if b >= 0x40 && b <= 0x7E {
		h.csiDispatch(p.csiPrivate, nil, p.interm[:p.intermLen], b)
		p.state = stateGround
		return
	}
	if b == 0x7F {
		return
	}
	p.state = stateGround
}

func (p *parser) stepCSIParam(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	switch {
	case b >= '0' && b <= '9':
		p.hasCurParam = true
		p.curValSet = true
		v := p.curVal*10 + int(b-'0')
		if v > maxParamValue {
			v = maxParamValue
		}
		p.curVal = v
	case b == ':':
		p.hasCurParam = true
		p.finishSubParam()
	case b == ';':
		p.finishParam()
		p.pendingParam = true
	case b >= 0x3C && b <= 0x3F:
		p.state = stateCSIIgnore
	case b >= 0x20 && b <= 0x2F:
		if p.hasCurParam || p.pendingParam {
			p.finishParam()
			p.pendingParam = false
		}
		p.collectInterm(b)
		p.state = stateCSIIntermediate
	case b >= 0x40 && b <= 0x7E:
		if p.hasCurParam || p.pendingParam {
			p.finishParam()
			p.pendingParam = false
		}
		h.csiDispatch(p.csiPrivate, p.csiParams, p.interm[:p.intermLen], b)
		p.state = stateGround
	}
}

func (p *parser) stepCSIIntermediate(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	if b >= 0x20 && b <= 0x2F {
		p.collectInterm(b)
		return
	}
	if b >= 0x30 && b <= 0x3F {
		p.state = stateCSIIgnore
		return
	}
	if b >= 0x40 && b <= 0x7E {
		h.csiDispatch(p.csiPrivate, p.csiParams, p.interm[:p.intermLen], b)
		p.state = stateGround
		return
	}
}

func (p *parser) stepCSIIgnore(b byte, h parserHandler) {
	if b < 0x20 {
		h.execute(b)
		return
	}
	if b >= 0x40 && b <= 0x7E {
		p.state = stateGround
	}
}

func (p *parser) resetOSCBuf() {
	if cap(p.oscBuf) > 64<<10 {
		p.oscBuf = make([]byte, 0, 256)
		return
	}
	p.oscBuf = p.oscBuf[:0]
}

func (p *parser) resetAPCBuf() {
	if cap(p.apcBuf) > 64<<10 {
		p.apcBuf = make([]byte, 0, 256)
		return
	}
	p.apcBuf = p.apcBuf[:0]
}

func (p *parser) stepOSCString(b byte, h parserHandler) {
	switch b {
	case 0x07: // BEL terminates OSC
		h.oscDispatch(p.oscBuf)
		p.resetOSCBuf()
		p.state = stateGround
	case 0x18, 0x1A: // CAN, SUB abort
		p.resetOSCBuf()
		p.state = stateGround
	case 0x1B: // ESC may be ST (ESC \)
		p.state = stateOSCEsc
	default:
		if b >= 0x20 && len(p.oscBuf) < maxOSCBytes {
			p.oscBuf = append(p.oscBuf, b)
		}
	}
}

func (p *parser) stepOSCEsc(b byte, h parserHandler) {
	if b == '\\' {
		h.oscDispatch(p.oscBuf)
		p.resetOSCBuf()
		p.state = stateGround
		return
	}
	// Incomplete OSC aborted by a new ESC sequence.
	p.resetOSCBuf()
	p.enterEscape()
	p.step(b, h)
}

func (p *parser) stepAPCString(b byte, h parserHandler) {
	switch b {
	case 0x18, 0x1A: // CAN, SUB abort
		p.resetAPCBuf()
		p.state = stateGround
	case 0x1B: // ESC may be ST (ESC \)
		p.state = stateAPCEsc
	default:
		if b >= 0x20 && len(p.apcBuf) < maxAPCBytes {
			p.apcBuf = append(p.apcBuf, b)
		}
	}
}

func (p *parser) stepAPCEsc(b byte, h parserHandler) {
	if b == '\\' {
		h.apcDispatch(p.apcBuf)
		p.resetAPCBuf()
		p.state = stateGround
		return
	}
	// Incomplete APC aborted by a new ESC sequence.
	p.resetAPCBuf()
	p.enterEscape()
	p.step(b, h)
}

func (p *parser) stepIgnoreString(b byte) {
	switch b {
	case 0x18, 0x1A: // CAN, SUB
		p.state = stateGround
	case 0x1B:
		p.state = stateIgnoreEsc
	}
}

func (p *parser) stepIgnoreEsc(b byte, h parserHandler) {
	if b == '\\' {
		p.state = stateGround
		return
	}
	p.enterEscape()
	p.step(b, h)
}
