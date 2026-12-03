package terminal

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	glyphNamespaceStart rune = 0x100000
	glyphNamespaceEnd   rune = 0x1003FF
	glyphNamespaceSlots      = int(glyphNamespaceEnd-glyphNamespaceStart) + 1

	maxGlyphPayloadBytes = 32 * 1024
	maxGlyphLayers       = 128
	maxGlyphSegments     = 2048
	maxGlyphTexCache     = 4096
)

var (
	errOutlineTooLarge = errors.New("outline_too_large")
	errMalformedVG     = errors.New("malformed_payload")
)

type glyphFitMode uint8

const (
	fitContain glyphFitMode = iota
	fitCover
	fitStretch
)

type glyphFillRule uint8

const (
	fillNonZero glyphFillRule = iota
	fillEvenOdd
)

type glyphLineCap uint8

const (
	capButt glyphLineCap = iota
	capRound
	capSquare
)

type glyphLineJoin uint8

const (
	joinMiter glyphLineJoin = iota
	joinRound
	joinBevel
)

type glyphPaintKind uint8

const (
	paintSolid glyphPaintKind = iota
	paintFG
	paintLinearGrad
	paintRadialGrad
)

type glyphGradStop struct {
	offset float64
	kind   glyphPaintKind // paintSolid or paintFG
	color  color.NRGBA
	alpha  float64 // multiplier when kind == paintFG
}

type glyphPaint struct {
	kind  glyphPaintKind
	color color.NRGBA
	alpha float64 // used for paintFG
	x1    float64
	y1    float64
	x2    float64 // for lin: x2; for rad: radius
	y2    float64 // for lin: y2
	stops []glyphGradStop
}

func (p glyphPaint) usesFG() bool {
	if p.kind == paintFG {
		return true
	}
	for _, s := range p.stops {
		if s.kind == paintFG {
			return true
		}
	}
	return false
}

type glyphMatrix struct {
	a, b, c, d, e, f float64
}

func identityMatrix() glyphMatrix {
	return glyphMatrix{a: 1, d: 1}
}

func (m glyphMatrix) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

type glyphLayerKind uint8

const (
	layerFill glyphLayerKind = iota
	layerStroke
	layerClip
)

type pathCmdKind uint8

const (
	cmdMoveTo pathCmdKind = iota
	cmdLineTo
	cmdCubicTo
	cmdClose
)

type pathCmd struct {
	kind pathCmdKind
	pts  [3][2]float64
}

type vgLayer struct {
	kind        glyphLayerKind
	fillRule    glyphFillRule
	strokeWidth float64
	lineCap     glyphLineCap
	lineJoin    glyphLineJoin
	clipCount   int
	paint       glyphPaint
	matrix      glyphMatrix
	cmds        []pathCmd
}

type glyphViewBox struct {
	x, y, w, h float64
}

type glyphEntry struct {
	gen    uint64
	vb     glyphViewBox
	fit    glyphFitMode
	alignX float64
	alignY float64
	width  int // 1 or 2
	layers []vgLayer
	usesFG bool
}

type glyphCacheKey struct {
	gen    uint64
	width  int
	height int
	fgRGBA uint32
}

type glyphManager struct {
	mu            sync.Mutex
	slots         [glyphNamespaceSlots]*glyphEntry
	nextGen       uint64
	texCache      map[glyphCacheKey]rl.Texture2D
	pendingUnload []rl.Texture2D
}

func newGlyphManager() *glyphManager {
	return &glyphManager{
		texCache: make(map[glyphCacheKey]rl.Texture2D),
	}
}

func isGlyphCodepoint(cp rune) bool {
	return cp >= glyphNamespaceStart && cp <= glyphNamespaceEnd
}

func (m *glyphManager) lookup(cp rune) (*glyphEntry, bool) {
	if !isGlyphCodepoint(cp) {
		return nil, false
	}
	m.mu.Lock()
	entry := m.slots[cp-glyphNamespaceStart]
	m.mu.Unlock()
	if entry == nil {
		return nil, false
	}
	return entry, true
}

func (m *glyphManager) evictGenLocked(gen uint64) {
	if gen == 0 {
		return
	}
	for k, tex := range m.texCache {
		if k.gen == gen {
			if tex.ID != 0 {
				m.pendingUnload = append(m.pendingUnload, tex)
			}
			delete(m.texCache, k)
		}
	}
}

// Clear limpa todos os slots do glossary da sessão (ex.: RIS / APC 25a1;c).
// Texturas carregadas são enfileiradas para liberação segura na thread principal.
func (m *glyphManager) Clear() {
	m.mu.Lock()
	for i := range m.slots {
		m.slots[i] = nil
	}
	for k, tex := range m.texCache {
		if tex.ID != 0 {
			m.pendingUnload = append(m.pendingUnload, tex)
		}
		delete(m.texCache, k)
	}
	m.mu.Unlock()
}

// syncAndUnload libera na thread principal texturas pendentes de slots limpos/substituídos.
func (m *glyphManager) syncAndUnload() {
	m.mu.Lock()
	if len(m.pendingUnload) == 0 {
		m.mu.Unlock()
		return
	}
	toUnload := m.pendingUnload
	m.pendingUnload = nil
	m.mu.Unlock()

	for _, tex := range toUnload {
		if tex.ID != 0 {
			rl.UnloadTexture(tex)
		}
	}
}

// UnloadAll descarrega todas as texturas GPU gerenciadas (chamar na thread principal em Instance.Close).
func (m *glyphManager) UnloadAll() {
	m.mu.Lock()
	for i := range m.slots {
		m.slots[i] = nil
	}
	toUnload := make([]rl.Texture2D, 0, len(m.texCache)+len(m.pendingUnload))
	for k, tex := range m.texCache {
		if tex.ID != 0 {
			toUnload = append(toUnload, tex)
		}
		delete(m.texCache, k)
	}
	toUnload = append(toUnload, m.pendingUnload...)
	m.pendingUnload = nil
	m.mu.Unlock()

	for _, tex := range toUnload {
		if tex.ID != 0 {
			rl.UnloadTexture(tex)
		}
	}
}

// getOrCreateTexture retorna ou rasteriza/envia à GPU (na thread principal) a textura do glifo.
func (m *glyphManager) getOrCreateTexture(cp rune, widthPx, heightPx int, fg rl.Color) (rl.Texture2D, bool) {
	if !isGlyphCodepoint(cp) || widthPx <= 0 || heightPx <= 0 {
		return rl.Texture2D{}, false
	}

	m.mu.Lock()
	entry := m.slots[cp-glyphNamespaceStart]
	if entry == nil {
		m.mu.Unlock()
		return rl.Texture2D{}, false
	}
	var fgKey uint32
	if entry.usesFG {
		fgKey = (uint32(fg.R) << 24) | (uint32(fg.G) << 16) | (uint32(fg.B) << 8) | uint32(fg.A)
	}
	key := glyphCacheKey{
		gen:    entry.gen,
		width:  widthPx,
		height: heightPx,
		fgRGBA: fgKey,
	}
	if tex, ok := m.texCache[key]; ok {
		m.mu.Unlock()
		return tex, true
	}
	m.mu.Unlock()

	rgba := entry.rasterize(widthPx, heightPx, color.NRGBA{R: fg.R, G: fg.G, B: fg.B, A: fg.A})
	if rgba == nil {
		return rl.Texture2D{}, false
	}
	pixels := rgbaPremulToStraightBytes(rgba)

	rlImg := rl.NewImage(pixels, int32(widthPx), int32(heightPx), 1, rl.UncompressedR8g8b8a8)
	tex := rl.LoadTextureFromImage(rlImg)
	rl.SetTextureFilter(tex, rl.FilterBilinear)
	runtime.KeepAlive(pixels)

	m.mu.Lock()
	cur := m.slots[cp-glyphNamespaceStart]
	if cur == nil || cur.gen != entry.gen {
		m.mu.Unlock()
		if tex.ID != 0 {
			rl.UnloadTexture(tex)
		}
		return rl.Texture2D{}, false
	}
	if existing, ok := m.texCache[key]; ok {
		m.mu.Unlock()
		if tex.ID != 0 {
			rl.UnloadTexture(tex)
		}
		return existing, true
	}
	if len(m.texCache) >= maxGlyphTexCache {
		for k, oldTex := range m.texCache {
			if oldTex.ID != 0 {
				m.pendingUnload = append(m.pendingUnload, oldTex)
			}
			delete(m.texCache, k)
			break
		}
	}
	m.texCache[key] = tex
	m.mu.Unlock()
	return tex, true
}

func rgbaPremulToStraightBytes(img *image.RGBA) []byte {
	n := len(img.Pix)
	out := make([]byte, n)
	for i := 0; i < n; i += 4 {
		a := img.Pix[i+3]
		if a == 0 {
			continue
		}
		if a == 255 {
			out[i] = img.Pix[i]
			out[i+1] = img.Pix[i+1]
			out[i+2] = img.Pix[i+2]
			out[i+3] = 255
			continue
		}
		a32 := uint32(a)
		r := (uint32(img.Pix[i])*255 + a32/2) / a32
		g := (uint32(img.Pix[i+1])*255 + a32/2) / a32
		b := (uint32(img.Pix[i+2])*255 + a32/2) / a32
		if r > 255 {
			r = 255
		}
		if g > 255 {
			g = 255
		}
		if b > 255 {
			b = 255
		}
		out[i] = uint8(r)
		out[i+1] = uint8(g)
		out[i+2] = uint8(b)
		out[i+3] = a
	}
	return out
}

func (m *glyphManager) handleAPC(body []byte, replyFn func([]byte)) {
	if !bytes.HasPrefix(body, []byte("25a1;")) {
		return
	}
	rest := string(body[len("25a1;"):])
	verb := rest
	tail := ""
	hasTail := false
	if idx := strings.IndexByte(rest, ';'); idx >= 0 {
		verb = rest[:idx]
		tail = rest[idx+1:]
		hasTail = true
	}

	send := func(s string) {
		if replyFn != nil && s != "" {
			replyFn([]byte(s))
		}
	}

	switch verb {
	case "s":
		send("\x1b_25a1;s;fmt=vg\x1b\\")
	case "q":
		send(m.handleQuery(tail, hasTail))
	case "r":
		send(m.handleRegister(tail, hasTail))
	case "c":
		send(m.handleClear(tail, hasTail))
	default:
		if verb != "" {
			send(fmt.Sprintf("\x1b_25a1;%s;status=1;reason=unsupported\x1b\\", verb))
		}
	}
}

func parseHexCodepoint(s string) (rune, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return 0, false
		}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || v > 0x10FFFF {
		return 0, false
	}
	return rune(v), true
}

func (m *glyphManager) handleQuery(tail string, hasTail bool) string {
	if !hasTail || tail == "" {
		return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
	}
	var cpStr string
	hasCP := false
	hasGrapheme := false
	for _, field := range strings.Split(tail, ";") {
		if field == "" {
			return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
		}
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
		}
		switch k {
		case "cp":
			cpStr = v
			hasCP = true
		case "grapheme":
			hasGrapheme = true
		default:
			return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
		}
	}
	if hasGrapheme {
		return "\x1b_25a1;q;status=1;reason=unsupported\x1b\\"
	}
	if !hasCP {
		return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
	}
	cp, ok := parseHexCodepoint(cpStr)
	if !ok {
		return "\x1b_25a1;q;status=1;reason=malformed_query\x1b\\"
	}
	if _, registered := m.lookup(cp); registered {
		return fmt.Sprintf("\x1b_25a1;q;cp=%x;status=glossary\x1b\\", cp)
	}
	return fmt.Sprintf("\x1b_25a1;q;cp=%x;status=\x1b\\", cp)
}

func isRegisterHeaderField(field string) bool {
	if strings.ContainsAny(field, ":|") {
		return false
	}
	k, _, ok := strings.Cut(field, "=")
	if !ok {
		return false
	}
	switch k {
	case "cp", "fmt", "vb", "fit", "align", "width", "reply":
		return true
	default:
		return false
	}
}

func formatReply(verb string, hasCP bool, cp rune, replyMode int, errReason string) string {
	if replyMode == 0 {
		return ""
	}
	if errReason == "" {
		if replyMode != 2 {
			return ""
		}
		if hasCP {
			return fmt.Sprintf("\x1b_25a1;%s;cp=%x;status=0\x1b\\", verb, cp)
		}
		return fmt.Sprintf("\x1b_25a1;%s;status=0\x1b\\", verb)
	}
	if hasCP {
		return fmt.Sprintf("\x1b_25a1;%s;cp=%x;status=1;reason=%s\x1b\\", verb, cp, errReason)
	}
	return fmt.Sprintf("\x1b_25a1;%s;status=1;reason=%s\x1b\\", verb, errReason)
}

func parseReplyMode(v string) (int, bool) {
	switch v {
	case "0":
		return 0, true
	case "1":
		return 1, true
	case "2":
		return 2, true
	default:
		return 1, false
	}
}

func (m *glyphManager) handleRegister(tail string, hasTail bool) string {
	if !hasTail || tail == "" {
		return formatReply("r", false, 0, 1, "malformed_payload")
	}

	parts := strings.Split(tail, ";")
	var headerParts []string
	var payload string
	if len(parts) > 0 && isRegisterHeaderField(parts[len(parts)-1]) {
		headerParts = parts
	} else {
		headerParts = parts[:len(parts)-1]
		payload = parts[len(parts)-1]
	}

	replyMode := 1
	badReply := false
	cpStr := ""
	hasCPField := false
	fmtVal := ""
	vb := glyphViewBox{x: 0, y: 0, w: 1, h: 1}
	badVB := false
	fit := fitContain
	badFit := false
	alignX, alignY := 0.5, 0.5
	badAlign := false
	width := 1
	badWidth := false

	for _, field := range headerParts {
		if field == "" {
			return formatReply("r", false, 0, replyMode, "malformed_payload")
		}
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			return formatReply("r", false, 0, replyMode, "malformed_payload")
		}
		switch k {
		case "cp":
			cpStr = v
			hasCPField = true
		case "fmt":
			fmtVal = v
		case "vb":
			parsedVB, err := parseViewBox(v)
			if err != nil {
				badVB = true
			} else {
				vb = parsedVB
			}
		case "fit":
			switch v {
			case "contain":
				fit = fitContain
			case "cover":
				fit = fitCover
			case "stretch":
				fit = fitStretch
			default:
				badFit = true
			}
		case "align":
			ax, ay, err := parseAlign(v)
			if err != nil {
				badAlign = true
			} else {
				alignX, alignY = ax, ay
			}
		case "width":
			switch v {
			case "1":
				width = 1
			case "2":
				width = 2
			default:
				badWidth = true
			}
		case "reply":
			rm, ok := parseReplyMode(v)
			if !ok {
				badReply = true
			} else {
				replyMode = rm
			}
		default:
			return formatReply("r", false, 0, replyMode, "malformed_payload")
		}
	}

	if badReply {
		return formatReply("r", false, 0, 1, "malformed_payload")
	}

	var cp rune
	hasValidCP := false
	if !hasCPField {
		return formatReply("r", false, 0, replyMode, "malformed_payload")
	}
	parsedCP, ok := parseHexCodepoint(cpStr)
	if !ok {
		return formatReply("r", false, 0, replyMode, "malformed_payload")
	}
	cp = parsedCP
	hasValidCP = true

	if !isGlyphCodepoint(cp) {
		return formatReply("r", hasValidCP, cp, replyMode, "out_of_namespace")
	}

	if fmtVal != "" && fmtVal != "vg" {
		return formatReply("r", true, cp, replyMode, "unsupported_format")
	}

	if badVB || badFit || badAlign || badWidth {
		return formatReply("r", true, cp, replyMode, "malformed_payload")
	}

	if len(payload) > maxGlyphPayloadBytes {
		return formatReply("r", true, cp, replyMode, "outline_too_large")
	}
	if strings.TrimSpace(payload) == "" {
		return formatReply("r", true, cp, replyMode, "malformed_payload")
	}

	layers, usesFG, err := parseVG(payload)
	if err != nil {
		if errors.Is(err, errOutlineTooLarge) {
			return formatReply("r", true, cp, replyMode, "outline_too_large")
		}
		return formatReply("r", true, cp, replyMode, "malformed_payload")
	}

	m.mu.Lock()
	m.nextGen++
	idx := cp - glyphNamespaceStart
	if prev := m.slots[idx]; prev != nil {
		m.evictGenLocked(prev.gen)
	}
	m.slots[idx] = &glyphEntry{
		gen:    m.nextGen,
		vb:     vb,
		fit:    fit,
		alignX: alignX,
		alignY: alignY,
		width:  width,
		layers: layers,
		usesFG: usesFG,
	}
	m.mu.Unlock()

	return formatReply("r", true, cp, replyMode, "")
}

func (m *glyphManager) handleClear(tail string, hasTail bool) string {
	replyMode := 1
	badReply := false
	hasCP := false
	cpStr := ""

	if hasTail && tail != "" {
		for _, field := range strings.Split(tail, ";") {
			if field == "" {
				return formatReply("c", false, 0, replyMode, "malformed_payload")
			}
			k, v, ok := strings.Cut(field, "=")
			if !ok {
				return formatReply("c", false, 0, replyMode, "malformed_payload")
			}
			switch k {
			case "cp":
				cpStr = v
				hasCP = true
			case "reply":
				rm, ok := parseReplyMode(v)
				if !ok {
					badReply = true
				} else {
					replyMode = rm
				}
			default:
				return formatReply("c", false, 0, replyMode, "malformed_payload")
			}
		}
	}

	if badReply {
		return formatReply("c", false, 0, 1, "malformed_payload")
	}

	if hasCP {
		cp, ok := parseHexCodepoint(cpStr)
		if !ok {
			return formatReply("c", false, 0, replyMode, "malformed_payload")
		}
		if !isGlyphCodepoint(cp) {
			return formatReply("c", true, cp, replyMode, "out_of_namespace")
		}
		m.mu.Lock()
		idx := cp - glyphNamespaceStart
		if prev := m.slots[idx]; prev != nil {
			m.evictGenLocked(prev.gen)
			m.slots[idx] = nil
		}
		m.mu.Unlock()
		return formatReply("c", true, cp, replyMode, "")
	}

	m.Clear()
	return formatReply("c", false, 0, replyMode, "")
}

func parseFiniteFloat(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errMalformedVG
	}
	return v, nil
}

func parseViewBox(s string) (glyphViewBox, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return glyphViewBox{}, errMalformedVG
	}
	var vals [4]float64
	for i, p := range parts {
		v, err := parseFiniteFloat(p)
		if err != nil {
			return glyphViewBox{}, err
		}
		vals[i] = v
	}
	if vals[2] <= 0 || vals[3] <= 0 {
		return glyphViewBox{}, errMalformedVG
	}
	return glyphViewBox{x: vals[0], y: vals[1], w: vals[2], h: vals[3]}, nil
}

func parseAlign(s string) (float64, float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return 0, 0, errMalformedVG
	}
	ax, err := parseFiniteFloat(parts[0])
	if err != nil || ax < 0 || ax > 1 {
		return 0, 0, errMalformedVG
	}
	ay, err := parseFiniteFloat(parts[1])
	if err != nil || ay < 0 || ay > 1 {
		return 0, 0, errMalformedVG
	}
	return ax, ay, nil
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func indexTopLevelByte(s string, target byte) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && s[i] == target {
				return i
			}
		}
	}
	return -1
}

func parseVG(payload string) ([]vgLayer, bool, error) {
	rawLayers := strings.Split(payload, "|")
	if len(rawLayers) == 0 || len(rawLayers) > maxGlyphLayers {
		if len(rawLayers) > maxGlyphLayers {
			return nil, false, errOutlineTooLarge
		}
		return nil, false, errMalformedVG
	}

	layers := make([]vgLayer, 0, len(rawLayers))
	totalSegs := 0
	usesFG := false

	for _, rawLayer := range rawLayers {
		rawLayer = strings.TrimSpace(rawLayer)
		if rawLayer == "" {
			return nil, false, errMalformedVG
		}
		colonIdx := indexTopLevelByte(rawLayer, ':')
		if colonIdx <= 0 {
			return nil, false, errMalformedVG
		}
		header := rawLayer[:colonIdx]
		pathStr := strings.TrimSpace(rawLayer[colonIdx+1:])
		if pathStr == "" {
			return nil, false, errMalformedVG
		}

		layer, segCount, err := parseVGLayer(header, pathStr)
		if err != nil {
			return nil, false, err
		}
		totalSegs += segCount
		if totalSegs > maxGlyphSegments {
			return nil, false, errOutlineTooLarge
		}
		if layer.paint.usesFG() {
			usesFG = true
		}
		layers = append(layers, layer)
	}

	return layers, usesFG, nil
}

func parseVGLayer(header, pathStr string) (vgLayer, int, error) {
	args := splitTopLevel(header, ',')
	for i := range args {
		args[i] = strings.TrimSpace(args[i])
	}
	if len(args) < 2 || len(args) > 3 {
		return vgLayer{}, 0, errMalformedVG
	}

	kindSpec := args[0]
	var layer vgLayer
	layer.matrix = identityMatrix()

	switch {
	case strings.HasPrefix(kindSpec, "fill="):
		layer.kind = layerFill
		rule, err := parseFillRule(strings.TrimPrefix(kindSpec, "fill="))
		if err != nil {
			return vgLayer{}, 0, err
		}
		layer.fillRule = rule
		paint, err := parsePaint(args[1])
		if err != nil {
			return vgLayer{}, 0, err
		}
		layer.paint = paint
		if len(args) == 3 {
			mat, err := parseMatrixSpec(args[2])
			if err != nil {
				return vgLayer{}, 0, err
			}
			layer.matrix = mat
		}

	case strings.HasPrefix(kindSpec, "stroke="):
		layer.kind = layerStroke
		w, lc, lj, err := parseStrokeSpec(strings.TrimPrefix(kindSpec, "stroke="))
		if err != nil {
			return vgLayer{}, 0, err
		}
		layer.strokeWidth = w
		layer.lineCap = lc
		layer.lineJoin = lj
		paint, err := parsePaint(args[1])
		if err != nil {
			return vgLayer{}, 0, err
		}
		layer.paint = paint
		if len(args) == 3 {
			mat, err := parseMatrixSpec(args[2])
			if err != nil {
				return vgLayer{}, 0, err
			}
			layer.matrix = mat
		}

	case strings.HasPrefix(kindSpec, "clip="):
		layer.kind = layerClip
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(kindSpec, "clip=")))
		if err != nil || n <= 0 {
			return vgLayer{}, 0, errMalformedVG
		}
		layer.clipCount = n
		rule, err := parseFillRule(args[1])
		if err != nil {
			return vgLayer{}, 0, err
		}
		layer.fillRule = rule
		if len(args) == 3 {
			mat, err := parseMatrixSpec(args[2])
			if err != nil {
				return vgLayer{}, 0, err
			}
			layer.matrix = mat
		}

	default:
		return vgLayer{}, 0, errMalformedVG
	}

	cmds, segCount, err := parseSVGPath(pathStr)
	if err != nil {
		return vgLayer{}, 0, err
	}
	layer.cmds = cmds
	return layer, segCount, nil
}

func parseFillRule(s string) (glyphFillRule, error) {
	switch strings.TrimSpace(s) {
	case "nonzero":
		return fillNonZero, nil
	case "evenodd":
		return fillEvenOdd, nil
	default:
		return fillNonZero, errMalformedVG
	}
}

func parseStrokeSpec(s string) (float64, glyphLineCap, glyphLineJoin, error) {
	widthStr := s
	styleStr := ""
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		widthStr = s[:idx]
		styleStr = s[idx+1:]
	}
	w, err := parseFiniteFloat(widthStr)
	if err != nil || w <= 0 {
		return 0, capButt, joinMiter, errMalformedVG
	}
	lc := capButt
	lj := joinMiter
	if styleStr != "" {
		tokens := strings.FieldsFunc(styleStr, func(r rune) bool {
			return r == '/' || r == '-' || r == '+'
		})
		if len(tokens) == 0 {
			return 0, capButt, joinMiter, errMalformedVG
		}
		for _, tok := range tokens {
			switch strings.ToLower(tok) {
			case "butt":
				lc = capButt
			case "square":
				lc = capSquare
			case "round":
				lc = capRound
				lj = joinRound
			case "miter":
				lj = joinMiter
			case "bevel":
				lj = joinBevel
			default:
				return 0, capButt, joinMiter, errMalformedVG
			}
		}
	}
	return w, lc, lj, nil
}

func parseMatrixSpec(s string) (glyphMatrix, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "m") {
		return glyphMatrix{}, errMalformedVG
	}
	rest := strings.TrimSpace(s[1:])
	if strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")") {
		rest = rest[1 : len(rest)-1]
	}
	fields := strings.FieldsFunc(rest, func(r rune) bool {
		return unicode.IsSpace(r) || r == ','
	})
	if len(fields) != 6 {
		return glyphMatrix{}, errMalformedVG
	}
	var v [6]float64
	for i, f := range fields {
		val, err := parseFiniteFloat(f)
		if err != nil {
			return glyphMatrix{}, err
		}
		v[i] = val
	}
	return glyphMatrix{a: v[0], b: v[1], c: v[2], d: v[3], e: v[4], f: v[5]}, nil
}

func parseHexBytePair(hi, lo byte) (uint8, bool) {
	h, ok1 := hexVal(hi)
	l, ok2 := hexVal(lo)
	if !ok1 || !ok2 {
		return 0, false
	}
	return (h << 4) | l, true
}

func hexVal(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseSolidOrFGColor(s string) (glyphPaintKind, color.NRGBA, float64, error) {
	s = strings.TrimSpace(s)
	if s == "fg" {
		return paintFG, color.NRGBA{}, 1.0, nil
	}
	if strings.HasPrefix(s, "fg@") {
		alphaStr := strings.TrimPrefix(s, "fg@")
		var alpha float64
		var err error
		if strings.HasSuffix(alphaStr, "%") {
			pct, e := parseFiniteFloat(strings.TrimSuffix(alphaStr, "%"))
			err = e
			alpha = pct / 100.0
		} else {
			alpha, err = parseFiniteFloat(alphaStr)
		}
		if err != nil || alpha < 0 || alpha > 1 {
			return paintSolid, color.NRGBA{}, 0, errMalformedVG
		}
		return paintFG, color.NRGBA{}, alpha, nil
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) != 6 && len(hex) != 8 {
			return paintSolid, color.NRGBA{}, 0, errMalformedVG
		}
		r, ok1 := parseHexBytePair(hex[0], hex[1])
		g, ok2 := parseHexBytePair(hex[2], hex[3])
		b, ok3 := parseHexBytePair(hex[4], hex[5])
		if !ok1 || !ok2 || !ok3 {
			return paintSolid, color.NRGBA{}, 0, errMalformedVG
		}
		a := uint8(255)
		if len(hex) == 8 {
			var ok4 bool
			a, ok4 = parseHexBytePair(hex[6], hex[7])
			if !ok4 {
				return paintSolid, color.NRGBA{}, 0, errMalformedVG
			}
		}
		return paintSolid, color.NRGBA{R: r, G: g, B: b, A: a}, 1.0, nil
	}
	return paintSolid, color.NRGBA{}, 0, errMalformedVG
}

func parsePaint(s string) (glyphPaint, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "lin(") && strings.HasSuffix(s, ")") {
		return parseGradient(s[4:len(s)-1], true)
	}
	if strings.HasPrefix(s, "rad(") && strings.HasSuffix(s, ")") {
		return parseGradient(s[4:len(s)-1], false)
	}
	kind, col, alpha, err := parseSolidOrFGColor(s)
	if err != nil {
		return glyphPaint{}, err
	}
	return glyphPaint{kind: kind, color: col, alpha: alpha}, nil
}

func parseGradient(inner string, isLinear bool) (glyphPaint, error) {
	parts := splitTopLevel(inner, ',')
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return glyphPaint{}, errMalformedVG
		}
	}

	coordNeed := 3
	if isLinear {
		coordNeed = 4
	}
	if len(parts) < 2 {
		return glyphPaint{}, errMalformedVG
	}

	var coords []float64
	var stopParts []string

	firstFields := strings.Fields(parts[0])
	if len(firstFields) == coordNeed {
		for _, f := range firstFields {
			v, err := parseFiniteFloat(f)
			if err != nil {
				return glyphPaint{}, err
			}
			coords = append(coords, v)
		}
		stopParts = parts[1:]
	} else if len(parts) > coordNeed {
		for i := 0; i < coordNeed; i++ {
			v, err := parseFiniteFloat(parts[i])
			if err != nil {
				return glyphPaint{}, err
			}
			coords = append(coords, v)
		}
		stopParts = parts[coordNeed:]
	} else {
		return glyphPaint{}, errMalformedVG
	}

	if len(stopParts) == 0 {
		return glyphPaint{}, errMalformedVG
	}

	stops := make([]glyphGradStop, len(stopParts))
	allHaveOffset := true
	anyHasOffset := false
	for i, sp := range stopParts {
		fields := strings.Fields(sp)
		if len(fields) == 0 || len(fields) > 2 {
			return glyphPaint{}, errMalformedVG
		}
		kind, col, alpha, err := parseSolidOrFGColor(fields[0])
		if err != nil {
			return glyphPaint{}, err
		}
		stops[i] = glyphGradStop{
			kind:  kind,
			color: col,
			alpha: alpha,
		}
		if len(fields) == 2 {
			anyHasOffset = true
			offStr := fields[1]
			var off float64
			if strings.HasSuffix(offStr, "%") {
				pct, err := parseFiniteFloat(strings.TrimSuffix(offStr, "%"))
				if err != nil {
					return glyphPaint{}, err
				}
				off = pct / 100.0
			} else {
				off, err = parseFiniteFloat(offStr)
				if err != nil {
					return glyphPaint{}, err
				}
			}
			if off < 0 {
				off = 0
			} else if off > 1 {
				off = 1
			}
			stops[i].offset = off
		} else {
			allHaveOffset = false
		}
	}

	if !anyHasOffset {
		if len(stops) == 1 {
			stops[0].offset = 0
		} else {
			for i := range stops {
				stops[i].offset = float64(i) / float64(len(stops)-1)
			}
		}
	} else if !allHaveOffset {
		for i := range stops {
			if len(strings.Fields(stopParts[i])) == 1 {
				if len(stops) == 1 {
					stops[i].offset = 0
				} else {
					stops[i].offset = float64(i) / float64(len(stops)-1)
				}
			}
		}
	}

	sort.SliceStable(stops, func(i, j int) bool {
		return stops[i].offset < stops[j].offset
	})

	if isLinear {
		return glyphPaint{
			kind:  paintLinearGrad,
			x1:    coords[0],
			y1:    coords[1],
			x2:    coords[2],
			y2:    coords[3],
			stops: stops,
		}, nil
	}

	if coords[2] < 0 {
		return glyphPaint{}, errMalformedVG
	}
	return glyphPaint{
		kind:  paintRadialGrad,
		x1:    coords[0],
		y1:    coords[1],
		x2:    coords[2],
		stops: stops,
	}, nil
}

// --- SVG 2 Path Parser ---

type svgPathScanner struct {
	s   string
	pos int
}

func (sc *svgPathScanner) skipSep() {
	for sc.pos < len(sc.s) {
		c := sc.s[sc.pos]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',' {
			sc.pos++
		} else {
			break
		}
	}
}

func (sc *svgPathScanner) hasMore() bool {
	sc.skipSep()
	return sc.pos < len(sc.s)
}

func (sc *svgPathScanner) peekByte() byte {
	sc.skipSep()
	if sc.pos >= len(sc.s) {
		return 0
	}
	return sc.s[sc.pos]
}

func isSVGPathCmdByte(b byte) bool {
	switch b {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v',
		'C', 'c', 'S', 's', 'Q', 'q', 'T', 't',
		'A', 'a', 'Z', 'z':
		return true
	default:
		return false
	}
}

func (sc *svgPathScanner) nextNumber() (float64, error) {
	sc.skipSep()
	if sc.pos >= len(sc.s) {
		return 0, errMalformedVG
	}
	start := sc.pos
	if sc.s[sc.pos] == '+' || sc.s[sc.pos] == '-' {
		sc.pos++
	}
	hasDigit := false
	for sc.pos < len(sc.s) && sc.s[sc.pos] >= '0' && sc.s[sc.pos] <= '9' {
		hasDigit = true
		sc.pos++
	}
	if sc.pos < len(sc.s) && sc.s[sc.pos] == '.' {
		sc.pos++
		for sc.pos < len(sc.s) && sc.s[sc.pos] >= '0' && sc.s[sc.pos] <= '9' {
			hasDigit = true
			sc.pos++
		}
	}
	if !hasDigit {
		return 0, errMalformedVG
	}
	if sc.pos < len(sc.s) && (sc.s[sc.pos] == 'e' || sc.s[sc.pos] == 'E') {
		expPos := sc.pos
		sc.pos++
		if sc.pos < len(sc.s) && (sc.s[sc.pos] == '+' || sc.s[sc.pos] == '-') {
			sc.pos++
		}
		expDigits := false
		for sc.pos < len(sc.s) && sc.s[sc.pos] >= '0' && sc.s[sc.pos] <= '9' {
			expDigits = true
			sc.pos++
		}
		if !expDigits {
			sc.pos = expPos
		}
	}
	v, err := strconv.ParseFloat(sc.s[start:sc.pos], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errMalformedVG
	}
	return v, nil
}

func (sc *svgPathScanner) nextFlag() (bool, error) {
	sc.skipSep()
	if sc.pos >= len(sc.s) {
		return false, errMalformedVG
	}
	b := sc.s[sc.pos]
	sc.pos++
	switch b {
	case '0':
		return false, nil
	case '1':
		return true, nil
	default:
		return false, errMalformedVG
	}
}

func parseSVGPath(pathStr string) ([]pathCmd, int, error) {
	sc := &svgPathScanner{s: pathStr}
	var cmds []pathCmd
	segCount := 0
	addSeg := func() error {
		segCount++
		if segCount > maxGlyphSegments {
			return errOutlineTooLarge
		}
		return nil
	}

	var curX, curY float64
	var startX, startY float64
	var lastCubicX, lastCubicY float64
	var lastQuadX, lastQuadY float64
	var prevCmd byte
	hasSubpath := false

	for sc.hasMore() {
		b := sc.peekByte()
		var cmd byte
		if isSVGPathCmdByte(b) {
			cmd = b
			sc.pos++
		} else {
			if prevCmd == 0 {
				return nil, 0, errMalformedVG
			}
			switch prevCmd {
			case 'M':
				cmd = 'L'
			case 'm':
				cmd = 'l'
			case 'Z', 'z':
				return nil, 0, errMalformedVG
			default:
				cmd = prevCmd
			}
		}

		if cmd != 'M' && cmd != 'm' && !hasSubpath {
			return nil, 0, errMalformedVG
		}

		switch cmd {
		case 'M', 'm':
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'm' && hasSubpath {
				x += curX
				y += curY
			}
			curX, curY = x, y
			startX, startY = x, y
			hasSubpath = true
			cmds = append(cmds, pathCmd{kind: cmdMoveTo, pts: [3][2]float64{{x, y}}})

		case 'L', 'l':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'l' {
				x += curX
				y += curY
			}
			curX, curY = x, y
			cmds = append(cmds, pathCmd{kind: cmdLineTo, pts: [3][2]float64{{x, y}}})

		case 'H', 'h':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'h' {
				x += curX
			}
			curX = x
			cmds = append(cmds, pathCmd{kind: cmdLineTo, pts: [3][2]float64{{curX, curY}}})

		case 'V', 'v':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'v' {
				y += curY
			}
			curY = y
			cmds = append(cmds, pathCmd{kind: cmdLineTo, pts: [3][2]float64{{curX, curY}}})

		case 'C', 'c':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			x1, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y1, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			x2, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y2, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'c' {
				x1 += curX
				y1 += curY
				x2 += curX
				y2 += curY
				x += curX
				y += curY
			}
			lastCubicX, lastCubicY = x2, y2
			curX, curY = x, y
			cmds = append(cmds, pathCmd{kind: cmdCubicTo, pts: [3][2]float64{{x1, y1}, {x2, y2}, {x, y}}})

		case 'S', 's':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			x2, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y2, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 's' {
				x2 += curX
				y2 += curY
				x += curX
				y += curY
			}
			x1, y1 := curX, curY
			if prevCmd == 'C' || prevCmd == 'c' || prevCmd == 'S' || prevCmd == 's' {
				x1 = 2*curX - lastCubicX
				y1 = 2*curY - lastCubicY
			}
			lastCubicX, lastCubicY = x2, y2
			curX, curY = x, y
			cmds = append(cmds, pathCmd{kind: cmdCubicTo, pts: [3][2]float64{{x1, y1}, {x2, y2}, {x, y}}})

		case 'Q', 'q':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			qx, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			qy, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'q' {
				qx += curX
				qy += curY
				x += curX
				y += curY
			}
			lastQuadX, lastQuadY = qx, qy
			c1x := curX + (2.0/3.0)*(qx-curX)
			c1y := curY + (2.0/3.0)*(qy-curY)
			c2x := x + (2.0/3.0)*(qx-x)
			c2y := y + (2.0/3.0)*(qy-y)
			curX, curY = x, y
			cmds = append(cmds, pathCmd{kind: cmdCubicTo, pts: [3][2]float64{{c1x, c1y}, {c2x, c2y}, {x, y}}})

		case 'T', 't':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 't' {
				x += curX
				y += curY
			}
			qx, qy := curX, curY
			if prevCmd == 'Q' || prevCmd == 'q' || prevCmd == 'T' || prevCmd == 't' {
				qx = 2*curX - lastQuadX
				qy = 2*curY - lastQuadY
			}
			lastQuadX, lastQuadY = qx, qy
			c1x := curX + (2.0/3.0)*(qx-curX)
			c1y := curY + (2.0/3.0)*(qy-curY)
			c2x := x + (2.0/3.0)*(qx-x)
			c2y := y + (2.0/3.0)*(qy-y)
			curX, curY = x, y
			cmds = append(cmds, pathCmd{kind: cmdCubicTo, pts: [3][2]float64{{c1x, c1y}, {c2x, c2y}, {x, y}}})

		case 'A', 'a':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			rx, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			ry, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			xRot, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			largeArc, err := sc.nextFlag()
			if err != nil {
				return nil, 0, err
			}
			sweep, err := sc.nextFlag()
			if err != nil {
				return nil, 0, err
			}
			x, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			y, err := sc.nextNumber()
			if err != nil {
				return nil, 0, err
			}
			if cmd == 'a' {
				x += curX
				y += curY
			}
			arcCmds := arcToCubicCmds(curX, curY, rx, ry, xRot, largeArc, sweep, x, y)
			cmds = append(cmds, arcCmds...)
			curX, curY = x, y

		case 'Z', 'z':
			if err := addSeg(); err != nil {
				return nil, 0, err
			}
			cmds = append(cmds, pathCmd{kind: cmdClose})
			curX, curY = startX, startY
		}

		prevCmd = cmd
	}

	if len(cmds) == 0 {
		return nil, 0, errMalformedVG
	}
	return cmds, segCount, nil
}

func vectorAngle(ux, uy, vx, vy float64) float64 {
	dot := ux*vx + uy*vy
	den := math.Hypot(ux, uy) * math.Hypot(vx, vy)
	if den == 0 {
		return 0
	}
	c := dot / den
	if c > 1 {
		c = 1
	} else if c < -1 {
		c = -1
	}
	ang := math.Acos(c)
	if ux*vy-uy*vx < 0 {
		ang = -ang
	}
	return ang
}

func arcToCubicCmds(x1, y1, rx, ry, phiDeg float64, largeArc, sweep bool, x2, y2 float64) []pathCmd {
	if x1 == x2 && y1 == y2 {
		return nil
	}
	if rx == 0 || ry == 0 {
		return []pathCmd{{kind: cmdLineTo, pts: [3][2]float64{{x2, y2}}}}
	}
	rx = math.Abs(rx)
	ry = math.Abs(ry)
	phi := phiDeg * math.Pi / 180.0
	cosPhi := math.Cos(phi)
	sinPhi := math.Sin(phi)

	dx2 := (x1 - x2) * 0.5
	dy2 := (y1 - y2) * 0.5
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2

	rx2 := rx * rx
	ry2 := ry * ry
	x1p2 := x1p * x1p
	y1p2 := y1p * y1p

	lambda := x1p2/rx2 + y1p2/ry2
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
		rx2 = rx * rx
		ry2 = ry * ry
	}

	num := rx2*ry2 - rx2*y1p2 - ry2*x1p2
	if num < 0 {
		num = 0
	}
	den := rx2*y1p2 + ry2*x1p2
	coef := 0.0
	if den > 0 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx

	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)*0.5
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)*0.5

	ux := (x1p - cxp) / rx
	uy := (y1p - cyp) / ry
	vx := (-x1p - cxp) / rx
	vy := (-y1p - cyp) / ry

	theta1 := vectorAngle(1, 0, ux, uy)
	dtheta := vectorAngle(ux, uy, vx, vy)
	if !sweep && dtheta > 0 {
		dtheta -= 2 * math.Pi
	} else if sweep && dtheta < 0 {
		dtheta += 2 * math.Pi
	}

	nSegs := int(math.Ceil(math.Abs(dtheta) / (math.Pi * 0.5)))
	if nSegs < 1 {
		nSegs = 1
	}
	dt := dtheta / float64(nSegs)
	out := make([]pathCmd, 0, nSegs)

	mapPt := func(px, py float64) [2]float64 {
		return [2]float64{
			cx + cosPhi*rx*px - sinPhi*ry*py,
			cy + sinPhi*rx*px + cosPhi*ry*py,
		}
	}

	for i := 0; i < nSegs; i++ {
		t0 := theta1 + float64(i)*dt
		t1 := t0 + dt
		alpha := (4.0 / 3.0) * math.Tan(dt*0.25)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p1 := mapPt(c0-alpha*s0, s0+alpha*c0)
		p2 := mapPt(c1+alpha*s1, s1-alpha*c1)
		p3 := mapPt(c1, s1)
		out = append(out, pathCmd{kind: cmdCubicTo, pts: [3][2]float64{p1, p2, p3}})
	}
	return out
}

// --- Pure Go Rasterizer (image.RGBA) ---

type vec2 struct {
	x, y float64
}

type subPath struct {
	pts    []vec2
	closed bool
}

type viewBoxTransform struct {
	vx, vy float64
	sx, sy float64
	ox, oy float64
}

func computeViewBoxTransform(vb glyphViewBox, fit glyphFitMode, alignX, alignY float64, wPx, hPx int) viewBoxTransform {
	w := float64(wPx)
	h := float64(hPx)
	switch fit {
	case fitStretch:
		return viewBoxTransform{
			vx: vb.x, vy: vb.y,
			sx: w / vb.w, sy: h / vb.h,
			ox: 0, oy: 0,
		}
	case fitCover:
		s := math.Max(w/vb.w, h/vb.h)
		return viewBoxTransform{
			vx: vb.x, vy: vb.y,
			sx: s, sy: s,
			ox: (w - vb.w*s) * alignX,
			oy: (h - vb.h*s) * alignY,
		}
	default: // fitContain
		s := math.Min(w/vb.w, h/vb.h)
		return viewBoxTransform{
			vx: vb.x, vy: vb.y,
			sx: s, sy: s,
			ox: (w - vb.w*s) * alignX,
			oy: (h - vb.h*s) * alignY,
		}
	}
}

func (vt viewBoxTransform) toPixel(x, y float64) vec2 {
	return vec2{
		x: vt.ox + (x-vt.vx)*vt.sx,
		y: vt.oy + (y-vt.vy)*vt.sy,
	}
}

func flattenCubic(p0, p1, p2, p3 vec2, tolSq float64, depth int, out *[]vec2) {
	if depth >= 10 {
		*out = append(*out, p3)
		return
	}
	dx := p3.x - p0.x
	dy := p3.y - p0.y
	d2 := math.Abs((p1.x-p3.x)*dy - (p1.y-p3.y)*dx)
	d3 := math.Abs((p2.x-p3.x)*dy - (p2.y-p3.y)*dx)
	lenSq := dx*dx + dy*dy
	if lenSq == 0 {
		if math.Hypot(p1.x-p0.x, p1.y-p0.y)+math.Hypot(p2.x-p0.x, p2.y-p0.y) <= math.Sqrt(tolSq) {
			*out = append(*out, p3)
			return
		}
	} else if (d2+d3)*(d2+d3) <= tolSq*lenSq {
		*out = append(*out, p3)
		return
	}

	m01 := vec2{(p0.x + p1.x) * 0.5, (p0.y + p1.y) * 0.5}
	m12 := vec2{(p1.x + p2.x) * 0.5, (p1.y + p2.y) * 0.5}
	m23 := vec2{(p2.x + p3.x) * 0.5, (p2.y + p3.y) * 0.5}
	m012 := vec2{(m01.x + m12.x) * 0.5, (m01.y + m12.y) * 0.5}
	m123 := vec2{(m12.x + m23.x) * 0.5, (m12.y + m23.y) * 0.5}
	m0123 := vec2{(m012.x + m123.x) * 0.5, (m012.y + m123.y) * 0.5}

	flattenCubic(p0, m01, m012, m0123, tolSq, depth+1, out)
	flattenCubic(m0123, m123, m23, p3, tolSq, depth+1, out)
}

func buildSubPaths(cmds []pathCmd, mapFn func(x, y float64) vec2, tolPx float64) []subPath {
	tolSq := tolPx * tolPx
	var paths []subPath
	var cur *subPath
	var curPt vec2

	for _, cmd := range cmds {
		switch cmd.kind {
		case cmdMoveTo:
			p := mapFn(cmd.pts[0][0], cmd.pts[0][1])
			paths = append(paths, subPath{pts: []vec2{p}})
			cur = &paths[len(paths)-1]
			curPt = p
		case cmdLineTo:
			if cur == nil {
				continue
			}
			p := mapFn(cmd.pts[0][0], cmd.pts[0][1])
			cur.pts = append(cur.pts, p)
			curPt = p
		case cmdCubicTo:
			if cur == nil {
				continue
			}
			p1 := mapFn(cmd.pts[0][0], cmd.pts[0][1])
			p2 := mapFn(cmd.pts[1][0], cmd.pts[1][1])
			p3 := mapFn(cmd.pts[2][0], cmd.pts[2][1])
			flattenCubic(curPt, p1, p2, p3, tolSq, 0, &cur.pts)
			curPt = p3
		case cmdClose:
			if cur == nil {
				continue
			}
			cur.closed = true
			if len(cur.pts) > 0 {
				curPt = cur.pts[0]
			}
		}
	}
	return paths
}

type scanEdge struct {
	x0, y0 float64
	x1, y1 float64
	dir    int
}

type scanHit struct {
	x   float64
	dir int
}

func rasterizeFillMask(paths []subPath, rule glyphFillRule, w, h int) []uint8 {
	mask := make([]uint8, w*h)
	var edges []scanEdge
	minY := float64(h)
	maxY := 0.0

	addEdge := func(a, b vec2) {
		if a.y == b.y {
			return
		}
		dir := 1
		if a.y > b.y {
			a, b = b, a
			dir = -1
		}
		if b.y <= 0 || a.y >= float64(h) {
			return
		}
		if a.y < minY {
			minY = a.y
		}
		if b.y > maxY {
			maxY = b.y
		}
		edges = append(edges, scanEdge{x0: a.x, y0: a.y, x1: b.x, y1: b.y, dir: dir})
	}

	for _, sp := range paths {
		if len(sp.pts) < 2 {
			continue
		}
		for i := 0; i+1 < len(sp.pts); i++ {
			addEdge(sp.pts[i], sp.pts[i+1])
		}
		// Fill always closes subpaths implicitly per SVG spec
		addEdge(sp.pts[len(sp.pts)-1], sp.pts[0])
	}

	if len(edges) == 0 {
		return mask
	}

	yStart := int(math.Floor(minY))
	if yStart < 0 {
		yStart = 0
	}
	yEnd := int(math.Ceil(maxY))
	if yEnd > h {
		yEnd = h
	}

	const subSamples = 8
	rowCov := make([]float64, w)
	var hits []scanHit

	for y := yStart; y < yEnd; y++ {
		for i := range rowCov {
			rowCov[i] = 0
		}
		for s := 0; s < subSamples; s++ {
			sy := float64(y) + (float64(s)+0.5)/float64(subSamples)
			hits = hits[:0]
			for _, e := range edges {
				if e.y0 <= sy && sy < e.y1 {
					t := (sy - e.y0) / (e.y1 - e.y0)
					x := e.x0 + t*(e.x1-e.x0)
					hits = append(hits, scanHit{x: x, dir: e.dir})
				}
			}
			if len(hits) < 2 {
				continue
			}
			sort.Slice(hits, func(i, j int) bool {
				return hits[i].x < hits[j].x
			})

			winding := 0
			count := 0
			inside := false
			spanStart := 0.0

			for _, hit := range hits {
				wasInside := inside
				if rule == fillNonZero {
					winding += hit.dir
					inside = winding != 0
				} else {
					count++
					inside = (count & 1) == 1
				}
				if !wasInside && inside {
					spanStart = hit.x
				} else if wasInside && !inside {
					spanEnd := hit.x
					if spanEnd > 0 && spanStart < float64(w) {
						if spanStart < 0 {
							spanStart = 0
						}
						if spanEnd > float64(w) {
							spanEnd = float64(w)
						}
						px0 := int(math.Floor(spanStart))
						px1 := int(math.Floor(spanEnd))
						if px1 >= w {
							px1 = w - 1
						}
						for px := px0; px <= px1; px++ {
							l := math.Max(spanStart, float64(px))
							r := math.Min(spanEnd, float64(px+1))
							if r > l {
								rowCov[px] += r - l
							}
						}
					}
				}
			}
		}

		rowOff := y * w
		for px := 0; px < w; px++ {
			c := rowCov[px] / float64(subSamples)
			if c <= 0 {
				continue
			}
			if c > 1 {
				c = 1
			}
			mask[rowOff+px] = uint8(c*255.0 + 0.5)
		}
	}
	return mask
}

func pointInTri(px, py float64, a, b, c vec2) bool {
	s1 := (b.x-a.x)*(py-a.y) - (b.y-a.y)*(px-a.x)
	s2 := (c.x-b.x)*(py-b.y) - (c.y-b.y)*(px-b.x)
	s3 := (a.x-c.x)*(py-c.y) - (a.y-c.y)*(px-c.x)
	hasNeg := (s1 < 0) || (s2 < 0) || (s3 < 0)
	hasPos := (s1 > 0) || (s2 > 0) || (s3 > 0)
	return !(hasNeg && hasPos)
}

func rasterizeTriMax(mask []uint8, w, h int, a, b, c vec2) {
	minX := int(math.Floor(math.Min(a.x, math.Min(b.x, c.x))))
	maxX := int(math.Ceil(math.Max(a.x, math.Max(b.x, c.x))))
	minY := int(math.Floor(math.Min(a.y, math.Min(b.y, c.y))))
	maxY := int(math.Ceil(math.Max(a.y, math.Max(b.y, c.y))))

	if minX < 0 {
		minX = 0
	}
	if maxX > w {
		maxX = w
	}
	if minY < 0 {
		minY = 0
	}
	if maxY > h {
		maxY = h
	}
	if minX >= maxX || minY >= maxY {
		return
	}

	const sub = 8
	const invSub2 = 255.0 / float64(sub*sub)
	for py := minY; py < maxY; py++ {
		rowOff := py * w
		for px := minX; px < maxX; px++ {
			hits := 0
			for sy := 0; sy < sub; sy++ {
				fy := float64(py) + (float64(sy)+0.5)/float64(sub)
				for sx := 0; sx < sub; sx++ {
					fx := float64(px) + (float64(sx)+0.5)/float64(sub)
					if pointInTri(fx, fy, a, b, c) {
						hits++
					}
				}
			}
			if hits > 0 {
				val := uint8(float64(hits)*invSub2 + 0.5)
				if val > mask[rowOff+px] {
					mask[rowOff+px] = val
				}
			}
		}
	}
}

func rasterizeQuadMax(mask []uint8, w, h int, a, b, c, d vec2) {
	minX := int(math.Floor(math.Min(math.Min(a.x, b.x), math.Min(c.x, d.x))))
	maxX := int(math.Ceil(math.Max(math.Max(a.x, b.x), math.Max(c.x, d.x))))
	minY := int(math.Floor(math.Min(math.Min(a.y, b.y), math.Min(c.y, d.y))))
	maxY := int(math.Ceil(math.Max(math.Max(a.y, b.y), math.Max(c.y, d.y))))

	if minX < 0 {
		minX = 0
	}
	if maxX > w {
		maxX = w
	}
	if minY < 0 {
		minY = 0
	}
	if maxY > h {
		maxY = h
	}
	if minX >= maxX || minY >= maxY {
		return
	}

	const sub = 8
	const invSub2 = 255.0 / float64(sub*sub)
	for py := minY; py < maxY; py++ {
		rowOff := py * w
		for px := minX; px < maxX; px++ {
			hits := 0
			for sy := 0; sy < sub; sy++ {
				fy := float64(py) + (float64(sy)+0.5)/float64(sub)
				for sx := 0; sx < sub; sx++ {
					fx := float64(px) + (float64(sx)+0.5)/float64(sub)
					if pointInTri(fx, fy, a, b, c) || pointInTri(fx, fy, a, c, d) {
						hits++
					}
				}
			}
			if hits > 0 {
				val := uint8(float64(hits)*invSub2 + 0.5)
				if val > mask[rowOff+px] {
					mask[rowOff+px] = val
				}
			}
		}
	}
}

func rasterizeDiskMax(mask []uint8, w, h int, center vec2, radius float64, mapLocalToPx func(float64, float64) vec2, invLin [4]float64, hasInv bool) {
	// Bounding box from transformed cardinal axes
	p0 := mapLocalToPx(center.x-radius, center.y-radius)
	p1 := mapLocalToPx(center.x+radius, center.y-radius)
	p2 := mapLocalToPx(center.x+radius, center.y+radius)
	p3 := mapLocalToPx(center.x-radius, center.y+radius)

	minX := int(math.Floor(math.Min(math.Min(p0.x, p1.x), math.Min(p2.x, p3.x)))) - 1
	maxX := int(math.Ceil(math.Max(math.Max(p0.x, p1.x), math.Max(p2.x, p3.x)))) + 1
	minY := int(math.Floor(math.Min(math.Min(p0.y, p1.y), math.Min(p2.y, p3.y)))) - 1
	maxY := int(math.Ceil(math.Max(math.Max(p0.y, p1.y), math.Max(p2.y, p3.y)))) + 1

	if minX < 0 {
		minX = 0
	}
	if maxX > w {
		maxX = w
	}
	if minY < 0 {
		minY = 0
	}
	if maxY > h {
		maxY = h
	}
	if minX >= maxX || minY >= maxY || !hasInv {
		return
	}

	cPx := mapLocalToPx(center.x, center.y)
	rSq := radius * radius
	const sub = 8
	const invSub2 = 255.0 / float64(sub*sub)

	for py := minY; py < maxY; py++ {
		rowOff := py * w
		for px := minX; px < maxX; px++ {
			hits := 0
			for sy := 0; sy < sub; sy++ {
				dy := float64(py) + (float64(sy)+0.5)/float64(sub) - cPx.y
				for sx := 0; sx < sub; sx++ {
					dx := float64(px) + (float64(sx)+0.5)/float64(sub) - cPx.x
					lx := invLin[0]*dx + invLin[1]*dy
					ly := invLin[2]*dx + invLin[3]*dy
					if lx*lx+ly*ly <= rSq {
						hits++
					}
				}
			}
			if hits > 0 {
				val := uint8(float64(hits)*invSub2 + 0.5)
				if val > mask[rowOff+px] {
					mask[rowOff+px] = val
				}
			}
		}
	}
}

func rasterizeStrokeMask(layer vgLayer, vt viewBoxTransform, w, h int) []uint8 {
	mask := make([]uint8, w*h)

	// Linear mapping from local (viewBox after layer.matrix) to pixel space
	linA := layer.matrix.a * vt.sx
	linC := layer.matrix.c * vt.sx
	linB := layer.matrix.b * vt.sy
	linD := layer.matrix.d * vt.sy
	scaleMax := math.Max(math.Hypot(linA, linB), math.Hypot(linC, linD))
	if scaleMax <= 0 {
		return mask
	}
	tolLocal := 0.15 / scaleMax
	if tolLocal < 1e-4 {
		tolLocal = 1e-4
	}

	localPaths := buildSubPaths(layer.cmds, func(x, y float64) vec2 {
		return vec2{x: x, y: y}
	}, tolLocal)

	mapLocalToPx := func(x, y float64) vec2 {
		mx, my := layer.matrix.apply(x, y)
		return vt.toPixel(mx, my)
	}

	det := linA*linD - linC*linB
	var invLin [4]float64
	hasInv := math.Abs(det) > 1e-12
	if hasInv {
		invDet := 1.0 / det
		invLin = [4]float64{linD * invDet, -linC * invDet, -linB * invDet, linA * invDet}
	}

	hw := layer.strokeWidth * 0.5
	const miterLimit = 4.0

	for _, sp := range localPaths {
		// Deduplicate consecutive identical points
		pts := make([]vec2, 0, len(sp.pts))
		for _, p := range sp.pts {
			if len(pts) == 0 || math.Hypot(p.x-pts[len(pts)-1].x, p.y-pts[len(pts)-1].y) > 1e-6 {
				pts = append(pts, p)
			}
		}
		if sp.closed && len(pts) > 1 {
			if math.Hypot(pts[len(pts)-1].x-pts[0].x, pts[len(pts)-1].y-pts[0].y) <= 1e-6 {
				pts = pts[:len(pts)-1]
			}
		}

		if len(pts) == 0 {
			continue
		}
		if len(pts) == 1 {
			switch layer.lineCap {
			case capRound:
				rasterizeDiskMax(mask, w, h, pts[0], hw, mapLocalToPx, invLin, hasInv)
			case capSquare:
				a := mapLocalToPx(pts[0].x-hw, pts[0].y-hw)
				b := mapLocalToPx(pts[0].x+hw, pts[0].y-hw)
				c := mapLocalToPx(pts[0].x+hw, pts[0].y+hw)
				d := mapLocalToPx(pts[0].x-hw, pts[0].y+hw)
				rasterizeQuadMax(mask, w, h, a, b, c, d)
			}
			continue
		}

		nSegs := len(pts) - 1
		if sp.closed {
			nSegs = len(pts)
		}

		dirs := make([]vec2, nSegs)
		norms := make([]vec2, nSegs)

		for i := 0; i < nSegs; i++ {
			p0 := pts[i]
			p1 := pts[(i+1)%len(pts)]
			dx := p1.x - p0.x
			dy := p1.y - p0.y
			l := math.Hypot(dx, dy)
			if l == 0 {
				continue
			}
			ux, uy := dx/l, dy/l
			nx, ny := -uy, ux
			dirs[i] = vec2{ux, uy}
			norms[i] = vec2{nx, ny}

			q0 := mapLocalToPx(p0.x+nx*hw, p0.y+ny*hw)
			q1 := mapLocalToPx(p1.x+nx*hw, p1.y+ny*hw)
			q2 := mapLocalToPx(p1.x-nx*hw, p1.y-ny*hw)
			q3 := mapLocalToPx(p0.x-nx*hw, p0.y-ny*hw)
			rasterizeQuadMax(mask, w, h, q0, q1, q2, q3)
		}

		// Joins
		startJoin := 1
		endJoin := len(pts) - 1
		if sp.closed {
			startJoin = 0
			endJoin = len(pts)
		}
		for i := startJoin; i < endJoin; i++ {
			prevIdx := i - 1
			if prevIdx < 0 {
				prevIdx = nSegs - 1
			}
			currIdx := i % nSegs
			d1 := dirs[prevIdx]
			d2 := dirs[currIdx]
			n1 := norms[prevIdx]
			n2 := norms[currIdx]
			p := pts[i%len(pts)]

			if layer.lineJoin == joinRound {
				rasterizeDiskMax(mask, w, h, p, hw, mapLocalToPx, invLin, hasInv)
				continue
			}

			cross := d1.x*d2.y - d1.y*d2.x
			if math.Abs(cross) < 1e-9 {
				if d1.x*d2.x+d1.y*d2.y < 0 {
					// 180-degree reversal
					if layer.lineJoin == joinRound {
						rasterizeDiskMax(mask, w, h, p, hw, mapLocalToPx, invLin, hasInv)
					}
				}
				continue
			}

			sign := 1.0
			if cross > 0 {
				sign = -1.0
			}
			o1 := vec2{p.x + n1.x*hw*sign, p.y + n1.y*hw*sign}
			o2 := vec2{p.x + n2.x*hw*sign, p.y + n2.y*hw*sign}

			pPx := mapLocalToPx(p.x, p.y)
			o1Px := mapLocalToPx(o1.x, o1.y)
			o2Px := mapLocalToPx(o2.x, o2.y)

			if layer.lineJoin == joinBevel {
				rasterizeTriMax(mask, w, h, pPx, o1Px, o2Px)
				continue
			}

			// Miter join: intersect (o1 + t*d1) and (o2 + u*d2)
			den := d1.x*d2.y - d1.y*d2.x
			dx := o2.x - o1.x
			dy := o2.y - o1.y
			t := (dx*d2.y - dy*d2.x) / den
			miterPt := vec2{o1.x + t*d1.x, o1.y + t*d1.y}
			miterLen := math.Hypot(miterPt.x-p.x, miterPt.y-p.y)
			if miterLen <= miterLimit*hw {
				mPx := mapLocalToPx(miterPt.x, miterPt.y)
				rasterizeTriMax(mask, w, h, pPx, o1Px, mPx)
				rasterizeTriMax(mask, w, h, pPx, mPx, o2Px)
			} else {
				rasterizeTriMax(mask, w, h, pPx, o1Px, o2Px)
			}
		}

		// Caps for open subpaths
		if !sp.closed {
			// Start cap at pts[0] facing -dirs[0]
			switch layer.lineCap {
			case capRound:
				rasterizeDiskMax(mask, w, h, pts[0], hw, mapLocalToPx, invLin, hasInv)
			case capSquare:
				d := dirs[0]
				n := norms[0]
				p := pts[0]
				a := mapLocalToPx(p.x+n.x*hw, p.y+n.y*hw)
				b := mapLocalToPx(p.x-d.x*hw+n.x*hw, p.y-d.y*hw+n.y*hw)
				c := mapLocalToPx(p.x-d.x*hw-n.x*hw, p.y-d.y*hw-n.y*hw)
				dd := mapLocalToPx(p.x-n.x*hw, p.y-n.y*hw)
				rasterizeQuadMax(mask, w, h, a, b, c, dd)
			}

			// End cap at pts[last] facing +dirs[nSegs-1]
			lastP := pts[len(pts)-1]
			lastD := dirs[nSegs-1]
			lastN := norms[nSegs-1]
			switch layer.lineCap {
			case capRound:
				rasterizeDiskMax(mask, w, h, lastP, hw, mapLocalToPx, invLin, hasInv)
			case capSquare:
				a := mapLocalToPx(lastP.x+lastN.x*hw, lastP.y+lastN.y*hw)
				b := mapLocalToPx(lastP.x+lastD.x*hw+lastN.x*hw, lastP.y+lastD.y*hw+lastN.y*hw)
				c := mapLocalToPx(lastP.x+lastD.x*hw-lastN.x*hw, lastP.y+lastD.y*hw-lastN.y*hw)
				dd := mapLocalToPx(lastP.x-lastN.x*hw, lastP.y-lastN.y*hw)
				rasterizeQuadMax(mask, w, h, a, b, c, dd)
			}
		}
	}

	return mask
}

func resolvePaintColor(kind glyphPaintKind, base color.NRGBA, alphaMul float64, fg color.NRGBA) color.NRGBA {
	if kind == paintFG {
		a := float64(fg.A) * alphaMul
		if a < 0 {
			a = 0
		} else if a > 255 {
			a = 255
		}
		return color.NRGBA{R: fg.R, G: fg.G, B: fg.B, A: uint8(a + 0.5)}
	}
	return base
}

func evalGradientStops(t float64, stops []glyphGradStop, fg color.NRGBA) color.NRGBA {
	if len(stops) == 0 {
		return color.NRGBA{}
	}
	if t <= stops[0].offset || len(stops) == 1 {
		return resolvePaintColor(stops[0].kind, stops[0].color, stops[0].alpha, fg)
	}
	last := stops[len(stops)-1]
	if t >= last.offset {
		return resolvePaintColor(last.kind, last.color, last.alpha, fg)
	}
	for i := 0; i+1 < len(stops); i++ {
		s0, s1 := stops[i], stops[i+1]
		if t >= s0.offset && t <= s1.offset {
			span := s1.offset - s0.offset
			u := 0.0
			if span > 0 {
				u = (t - s0.offset) / span
			}
			c0 := resolvePaintColor(s0.kind, s0.color, s0.alpha, fg)
			c1 := resolvePaintColor(s1.kind, s1.color, s1.alpha, fg)

			// Interpolate in premultiplied space, then convert back to straight NRGBA
			a0 := float64(c0.A) / 255.0
			a1 := float64(c1.A) / 255.0
			a := a0 + (a1-a0)*u
			if a <= 1e-6 {
				return color.NRGBA{}
			}
			r := (float64(c0.R)*a0 + (float64(c1.R)*a1-float64(c0.R)*a0)*u) / a
			g := (float64(c0.G)*a0 + (float64(c1.G)*a1-float64(c0.G)*a0)*u) / a
			b := (float64(c0.B)*a0 + (float64(c1.B)*a1-float64(c0.B)*a0)*u) / a
			return color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: clampByte(a * 255.0),
			}
		}
	}
	return resolvePaintColor(last.kind, last.color, last.alpha, fg)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func blendPremulPixel(pix []byte, off int, sr, sg, sb, sa uint32) {
	if sa == 255 {
		pix[off] = uint8(sr)
		pix[off+1] = uint8(sg)
		pix[off+2] = uint8(sb)
		pix[off+3] = 255
		return
	}
	invA := 255 - sa
	dr := sr + (uint32(pix[off])*invA+127)/255
	dg := sg + (uint32(pix[off+1])*invA+127)/255
	db := sb + (uint32(pix[off+2])*invA+127)/255
	da := sa + (uint32(pix[off+3])*invA+127)/255
	if dr > 255 {
		dr = 255
	}
	if dg > 255 {
		dg = 255
	}
	if db > 255 {
		db = 255
	}
	if da > 255 {
		da = 255
	}
	pix[off] = uint8(dr)
	pix[off+1] = uint8(dg)
	pix[off+2] = uint8(db)
	pix[off+3] = uint8(da)
}

type activeClip struct {
	remaining int
	mask      []uint8
}

func (e *glyphEntry) rasterize(w, h int, fg color.NRGBA) *image.RGBA {
	if w <= 0 || h <= 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	vt := computeViewBoxTransform(e.vb, e.fit, e.alignX, e.alignY, w, h)

	var clips []activeClip

	applyClipAndPop := func(mask []uint8) {
		if len(clips) == 0 {
			return
		}
		for _, cl := range clips {
			for i, cov := range mask {
				if cov == 0 {
					continue
				}
				m := cl.mask[i]
				if m == 0 {
					mask[i] = 0
				} else if m < 255 {
					mask[i] = uint8((uint32(cov)*uint32(m) + 127) / 255)
				}
			}
		}
		kept := clips[:0]
		for _, cl := range clips {
			cl.remaining--
			if cl.remaining > 0 {
				kept = append(kept, cl)
			}
		}
		clips = kept
	}

	for _, layer := range e.layers {
		if layer.kind == layerClip {
			paths := buildSubPaths(layer.cmds, func(x, y float64) vec2 {
				mx, my := layer.matrix.apply(x, y)
				return vt.toPixel(mx, my)
			}, 0.15)
			clipMask := rasterizeFillMask(paths, layer.fillRule, w, h)
			// Intersect with any enclosing active clips before decrementing them.
			for _, cl := range clips {
				for i, cov := range clipMask {
					if cov > 0 {
						clipMask[i] = uint8((uint32(cov)*uint32(cl.mask[i]) + 127) / 255)
					}
				}
			}
			kept := clips[:0]
			for _, cl := range clips {
				cl.remaining--
				if cl.remaining > 0 {
					kept = append(kept, cl)
				}
			}
			clips = append(kept, activeClip{remaining: layer.clipCount, mask: clipMask})
			continue
		}

		var mask []uint8
		if layer.kind == layerFill {
			paths := buildSubPaths(layer.cmds, func(x, y float64) vec2 {
				mx, my := layer.matrix.apply(x, y)
				return vt.toPixel(mx, my)
			}, 0.15)
			mask = rasterizeFillMask(paths, layer.fillRule, w, h)
		} else {
			mask = rasterizeStrokeMask(layer, vt, w, h)
		}

		applyClipAndPop(mask)

		// Composite onto img (premultiplied Porter-Duff SourceOver)
		switch layer.paint.kind {
		case paintSolid, paintFG:
			c := resolvePaintColor(layer.paint.kind, layer.paint.color, layer.paint.alpha, fg)
			if c.A == 0 {
				continue
			}
			for i, cov := range mask {
				if cov == 0 {
					continue
				}
				sa := (uint32(c.A)*uint32(cov) + 127) / 255
				if sa == 0 {
					continue
				}
				sr := (uint32(c.R)*sa + 127) / 255
				sg := (uint32(c.G)*sa + 127) / 255
				sb := (uint32(c.B)*sa + 127) / 255

				off := i * 4
				blendPremulPixel(img.Pix, off, sr, sg, sb, sa)
			}

		case paintLinearGrad:
			mx1, my1 := layer.matrix.apply(layer.paint.x1, layer.paint.y1)
			mx2, my2 := layer.matrix.apply(layer.paint.x2, layer.paint.y2)
			p1 := vt.toPixel(mx1, my1)
			p2 := vt.toPixel(mx2, my2)
			dx := p2.x - p1.x
			dy := p2.y - p1.y
			len2 := dx*dx + dy*dy
			for py := 0; py < h; py++ {
				fy := float64(py) + 0.5
				rowIdx := py * w
				for px := 0; px < w; px++ {
					cov := mask[rowIdx+px]
					if cov == 0 {
						continue
					}
					t := 0.0
					if len2 > 0 {
						fx := float64(px) + 0.5
						t = ((fx-p1.x)*dx + (fy-p1.y)*dy) / len2
					}
					c := evalGradientStops(t, layer.paint.stops, fg)
					sa := (uint32(c.A)*uint32(cov) + 127) / 255
					if sa == 0 {
						continue
					}
					sr := (uint32(c.R)*sa + 127) / 255
					sg := (uint32(c.G)*sa + 127) / 255
					sb := (uint32(c.B)*sa + 127) / 255
					blendPremulPixel(img.Pix, (rowIdx+px)*4, sr, sg, sb, sa)
				}
			}

		case paintRadialGrad:
			mcx, mcy := layer.matrix.apply(layer.paint.x1, layer.paint.y1)
			cp := vt.toPixel(mcx, mcy)
			linA := layer.matrix.a * vt.sx
			linC := layer.matrix.c * vt.sx
			linB := layer.matrix.b * vt.sy
			linD := layer.matrix.d * vt.sy
			det := linA*linD - linC*linB
			hasInv := math.Abs(det) > 1e-12 && layer.paint.x2 > 0
			var invLin [4]float64
			if hasInv {
				invDet := 1.0 / det
				invLin = [4]float64{linD * invDet, -linC * invDet, -linB * invDet, linA * invDet}
			}
			for py := 0; py < h; py++ {
				dy := float64(py) + 0.5 - cp.y
				rowIdx := py * w
				for px := 0; px < w; px++ {
					cov := mask[rowIdx+px]
					if cov == 0 {
						continue
					}
					t := 1.0
					if hasInv {
						dx := float64(px) + 0.5 - cp.x
						lx := invLin[0]*dx + invLin[1]*dy
						ly := invLin[2]*dx + invLin[3]*dy
						t = math.Hypot(lx, ly) / layer.paint.x2
					}
					c := evalGradientStops(t, layer.paint.stops, fg)
					sa := (uint32(c.A)*uint32(cov) + 127) / 255
					if sa == 0 {
						continue
					}
					sr := (uint32(c.R)*sa + 127) / 255
					sg := (uint32(c.G)*sa + 127) / 255
					sb := (uint32(c.B)*sa + 127) / 255
					blendPremulPixel(img.Pix, (rowIdx+px)*4, sr, sg, sb, sa)
				}
			}
		}
	}

	return img
}
