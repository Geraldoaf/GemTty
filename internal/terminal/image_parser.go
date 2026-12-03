package terminal

import (
	"bytes"
	"strconv"
	"strings"
)

const (
	maxImagePayloadBytes = 32 * 1024 * 1024 // 32 MB limite por imagem
	maxCSIBufBytes       = 64
)

type imageProtocol uint8

const (
	protoITerm2 imageProtocol = iota + 1
	protoKitty
)

type imageCommand struct {
	Protocol            imageProtocol
	Base64Data          []byte
	Action              byte // Kitty: 'T', 't', 'p', 'd', 'q'
	Format              int  // Kitty: 100 (PNG), 32 (RGBA), 24 (RGB)
	Compression         byte // Kitty 'o': 0 (none), 'z' (zlib)
	Transmission        byte // Kitty 't': 'd' (direct), 'f' (file), 't' (temp file)
	SrcWidth            int  // Kitty: 's' (pixels para raw RGB/RGBA)
	SrcHeight           int  // Kitty: 'v'
	CropX               int  // Kitty: 'x' (crop origin X em pixels)
	CropY               int  // Kitty: 'y' (crop origin Y em pixels)
	CropW               int  // Kitty: 'w' (crop width em pixels)
	CropH               int  // Kitty: 'h' (crop height em pixels)
	Cols                int  // Largura desejada em colunas (0 = auto)
	Rows                int  // Altura desejada em linhas (0 = auto)
	WidthSpec           string
	HeightSpec          string
	PreserveAspectRatio bool
	ImageID             uint32
	PlacementID         uint32 // Kitty 'p'
	DeleteTarget        byte   // Kitty 'd': 'a', 'i', 'p', 'c'
	NoMoveCursor        bool   // Kitty 'C'=1
	ZIndex              int    // Kitty 'z'
	Quiet               int    // Kitty 'q'
}

type parserState uint8

const (
	stateNormal parserState = iota
	stateEsc
	stateCSI
	stateOSCPrefix
	stateAPCStart
	stateOSC1337
	stateKittyAPC
)

const osc1337Prefix = "1337;File="

type streamParser struct {
	state     parserState
	prefixBuf [len(osc1337Prefix)]byte
	prefixLen int

	csiBuf [maxCSIBufBytes]byte
	csiLen int

	payloadBuf bytes.Buffer
	overflow   bool
	sawEsc     bool

	kittyInChunk   bool
	kittyChunkCtrl map[string]string
	kittyChunkData bytes.Buffer
}

func newStreamParser() *streamParser {
	return &streamParser{
		state: stateNormal,
	}
}

// Feed separa texto normal (onText) de sequências de imagem (onImage) sem alocar no caminho normal.
func (parser *streamParser) Feed(data []byte, onText func([]byte), onImage func(imageCommand)) {
	pos := 0
	for pos < len(data) {
		switch parser.state {
		case stateNormal:
			escIdx := bytes.IndexByte(data[pos:], 0x1b)
			if escIdx < 0 {
				onText(data[pos:])
				return
			}
			if escIdx > 0 {
				onText(data[pos : pos+escIdx])
			}
			pos += escIdx + 1
			parser.state = stateEsc

		case stateEsc:
			currByte := data[pos]
			pos++
			switch currByte {
			case '[':
				parser.csiBuf[0] = 0x1b
				parser.csiBuf[1] = '['
				parser.csiLen = 2
				parser.state = stateCSI
			case ']':
				parser.prefixLen = 0
				parser.state = stateOSCPrefix
			case '_':
				parser.state = stateAPCStart
			default:
				onText([]byte{0x1b, currByte})
				parser.state = stateNormal
			}

		case stateCSI:
			currByte := data[pos]
			if parser.csiLen < maxCSIBufBytes {
				parser.csiBuf[parser.csiLen] = currByte
				parser.csiLen++
			}
			pos++
			// Byte final de uma sequência CSI fica em [0x40..0x7E]
			if currByte >= 0x40 && currByte <= 0x7E {
				onText(parser.csiBuf[:parser.csiLen])
				parser.csiLen = 0
				parser.state = stateNormal
			} else if parser.csiLen >= maxCSIBufBytes || currByte == 0x1b {
				// Sequência muito longa ou ESC inesperado: descarrega como texto normal
				if currByte == 0x1b {
					onText(parser.csiBuf[:parser.csiLen-1])
					parser.csiLen = 0
					parser.state = stateEsc
				} else {
					onText(parser.csiBuf[:parser.csiLen])
					parser.csiLen = 0
					parser.state = stateNormal
				}
			}

		case stateOSCPrefix:
			currByte := data[pos]
			if currByte == osc1337Prefix[parser.prefixLen] {
				parser.prefixBuf[parser.prefixLen] = currByte
				parser.prefixLen++
				pos++
				if parser.prefixLen == len(osc1337Prefix) {
					parser.payloadBuf.Reset()
					parser.overflow = false
					parser.sawEsc = false
					parser.state = stateOSC1337
				}
			} else {
				onText([]byte{0x1b, ']'})
				if parser.prefixLen > 0 {
					onText(parser.prefixBuf[:parser.prefixLen])
				}
				parser.state = stateNormal
				if currByte == 0x1b {
					parser.state = stateEsc
					pos++
				} else {
					onText([]byte{currByte})
					pos++
				}
			}

		case stateAPCStart:
			currByte := data[pos]
			pos++
			if currByte == 'G' {
				parser.payloadBuf.Reset()
				parser.overflow = false
				parser.sawEsc = false
				parser.state = stateKittyAPC
			} else {
				onText([]byte{0x1b, '_'})
				if currByte == 0x1b {
					parser.state = stateEsc
				} else {
					onText([]byte{currByte})
					parser.state = stateNormal
				}
			}

		case stateOSC1337:
			if parser.sawEsc {
				currByte := data[pos]
				pos++
				parser.sawEsc = false
				if currByte == '\\' {
					parser.finishOSC1337(onImage)
					parser.state = stateNormal
					continue
				}
				parser.appendPayloadByte(0x1b)
				parser.appendPayloadByte(currByte)
				continue
			}

			idx := bytes.IndexAny(data[pos:], "\x07\x1b")
			if idx < 0 {
				parser.appendPayload(data[pos:])
				return
			}
			if idx > 0 {
				parser.appendPayload(data[pos : pos+idx])
			}
			termByte := data[pos+idx]
			pos += idx + 1
			if termByte == 0x07 {
				parser.finishOSC1337(onImage)
				parser.state = stateNormal
			} else {
				parser.sawEsc = true
			}

		case stateKittyAPC:
			if parser.sawEsc {
				currByte := data[pos]
				pos++
				parser.sawEsc = false
				if currByte == '\\' {
					parser.finishKittyAPC(onImage)
					parser.state = stateNormal
					continue
				}
				parser.appendPayloadByte(0x1b)
				parser.appendPayloadByte(currByte)
				continue
			}

			idx := bytes.IndexByte(data[pos:], 0x1b)
			if idx < 0 {
				parser.appendPayload(data[pos:])
				return
			}
			if idx > 0 {
				parser.appendPayload(data[pos : pos+idx])
			}
			pos += idx + 1
			parser.sawEsc = true
		}
	}
}

func (parser *streamParser) appendPayload(chunk []byte) {
	if parser.overflow {
		return
	}
	if parser.payloadBuf.Len()+len(chunk) > maxImagePayloadBytes {
		parser.overflow = true
		parser.payloadBuf.Reset()
		return
	}
	parser.payloadBuf.Write(chunk)
}

func (parser *streamParser) appendPayloadByte(payloadByte byte) {
	if parser.overflow {
		return
	}
	if parser.payloadBuf.Len()+1 > maxImagePayloadBytes {
		parser.overflow = true
		parser.payloadBuf.Reset()
		return
	}
	parser.payloadBuf.WriteByte(payloadByte)
}

func (parser *streamParser) finishOSC1337(onImage func(imageCommand)) {
	if parser.overflow {
		parser.payloadBuf.Reset()
		return
	}
	parseOSC1337File(parser.payloadBuf.Bytes(), onImage)
	parser.payloadBuf.Reset()
}

func parseOSC1337File(raw []byte, onImage func(imageCommand)) {
	colonIdx := bytes.IndexByte(raw, ':')
	if colonIdx < 0 {
		return
	}

	paramsStr := string(raw[:colonIdx])
	b64Copy := make([]byte, len(raw)-colonIdx-1)
	copy(b64Copy, raw[colonIdx+1:])

	cmd := imageCommand{
		Protocol:            protoITerm2,
		Base64Data:          b64Copy,
		PreserveAspectRatio: true,
	}

	inline := false
	for _, part := range strings.Split(paramsStr, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])
		switch key {
		case "inline":
			inline = (val == "1")
		case "width":
			cmd.WidthSpec = val
		case "height":
			cmd.HeightSpec = val
		case "preserveAspectRatio":
			cmd.PreserveAspectRatio = (val != "0")
		}
	}

	if !inline || len(cmd.Base64Data) == 0 {
		return
	}
	onImage(cmd)
}

func (parser *streamParser) resetKittyChunk() {
	parser.kittyChunkData.Reset()
	parser.kittyInChunk = false
	parser.kittyChunkCtrl = nil
}

func (parser *streamParser) finishKittyAPC(onImage func(imageCommand)) {
	if parser.overflow {
		parser.payloadBuf.Reset()
		parser.resetKittyChunk()
		return
	}
	parser.handleKittyAPC(parser.payloadBuf.Bytes(), onImage)
	parser.payloadBuf.Reset()
}

func (parser *streamParser) handleKittyAPC(raw []byte, onImage func(imageCommand)) {
	semiIdx := bytes.IndexByte(raw, ';')
	var ctrlStr string
	var b64Part []byte
	if semiIdx >= 0 {
		ctrlStr = string(raw[:semiIdx])
		b64Part = raw[semiIdx+1:]
	} else {
		ctrlStr = string(raw)
	}

	ctrl := make(map[string]string)
	if ctrlStr != "" {
		for _, part := range strings.Split(ctrlStr, ",") {
			kv := strings.SplitN(part, "=", 2)
			if len(kv) == 2 {
				ctrl[kv[0]] = kv[1]
			}
		}
	}

	more := ctrl["m"] == "1"
	if more {
		if !parser.kittyInChunk {
			parser.kittyInChunk = true
			parser.kittyChunkCtrl = ctrl
			parser.kittyChunkData.Reset()
		} else {
			for key, val := range ctrl {
				parser.kittyChunkCtrl[key] = val
			}
		}
		if parser.kittyChunkData.Len()+len(b64Part) <= maxImagePayloadBytes {
			parser.kittyChunkData.Write(b64Part)
		} else {
			parser.resetKittyChunk()
		}
		return
	}

	var b64Final []byte
	if parser.kittyInChunk {
		for key, val := range ctrl {
			parser.kittyChunkCtrl[key] = val
		}
		ctrl = parser.kittyChunkCtrl
		if parser.kittyChunkData.Len()+len(b64Part) <= maxImagePayloadBytes {
			parser.kittyChunkData.Write(b64Part)
			b64Final = make([]byte, parser.kittyChunkData.Len())
			copy(b64Final, parser.kittyChunkData.Bytes())
		}
		parser.resetKittyChunk()
	} else {
		b64Final = make([]byte, len(b64Part))
		copy(b64Final, b64Part)
	}

	cmd := imageCommand{
		Protocol:     protoKitty,
		Base64Data:   b64Final,
		Action:       'T',
		Format:       32,
		Transmission: 'd',
	}

	if actionVal, ok := ctrl["a"]; ok && len(actionVal) > 0 {
		cmd.Action = actionVal[0]
	}
	if formatVal, ok := ctrl["f"]; ok {
		cmd.Format, _ = strconv.Atoi(formatVal)
	}
	if compVal, ok := ctrl["o"]; ok && len(compVal) > 0 {
		cmd.Compression = compVal[0]
	}
	if transVal, ok := ctrl["t"]; ok && len(transVal) > 0 {
		cmd.Transmission = transVal[0]
	}
	if srcWidthVal, ok := ctrl["s"]; ok {
		cmd.SrcWidth, _ = strconv.Atoi(srcWidthVal)
	}
	if srcHeightVal, ok := ctrl["v"]; ok {
		cmd.SrcHeight, _ = strconv.Atoi(srcHeightVal)
	}
	if cropXVal, ok := ctrl["x"]; ok {
		cmd.CropX, _ = strconv.Atoi(cropXVal)
	}
	if cropYVal, ok := ctrl["y"]; ok {
		cmd.CropY, _ = strconv.Atoi(cropYVal)
	}
	if cropWVal, ok := ctrl["w"]; ok {
		cmd.CropW, _ = strconv.Atoi(cropWVal)
	}
	if cropHVal, ok := ctrl["h"]; ok {
		cmd.CropH, _ = strconv.Atoi(cropHVal)
	}
	if colsVal, ok := ctrl["c"]; ok {
		cmd.Cols, _ = strconv.Atoi(colsVal)
	}
	if rowsVal, ok := ctrl["r"]; ok {
		cmd.Rows, _ = strconv.Atoi(rowsVal)
	}
	if idStr, ok := ctrl["i"]; ok {
		idVal, _ := strconv.ParseUint(idStr, 10, 32)
		cmd.ImageID = uint32(idVal)
	}
	if pidStr, ok := ctrl["p"]; ok {
		pidVal, _ := strconv.ParseUint(pidStr, 10, 32)
		cmd.PlacementID = uint32(pidVal)
	}
	if deleteVal, ok := ctrl["d"]; ok && len(deleteVal) > 0 {
		cmd.DeleteTarget = deleteVal[0]
	}
	if noMoveVal, ok := ctrl["C"]; ok && noMoveVal == "1" {
		cmd.NoMoveCursor = true
	}
	if zIndexVal, ok := ctrl["z"]; ok {
		cmd.ZIndex, _ = strconv.Atoi(zIndexVal)
	}
	if quietVal, ok := ctrl["q"]; ok {
		cmd.Quiet, _ = strconv.Atoi(quietVal)
	}

	onImage(cmd)
}
