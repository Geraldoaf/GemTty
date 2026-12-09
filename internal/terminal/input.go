package terminal

import (
	"gemtty/internal/session"
	"strings"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func keyPressed(key int32) bool {
	return rl.IsKeyPressed(key) || rl.IsKeyPressedRepeat(key)
}

func writeRune(sess session.Stream, ch rune, prefixEsc bool) {
	var buf [utf8.UTFMax + 1]byte
	byteCount := 0
	if prefixEsc {
		buf[0] = 0x1b
		byteCount = 1
	}
	byteCount += utf8.EncodeRune(buf[byteCount:], ch)
	_, _ = sess.Write(buf[:byteCount])
}

func HandleInput(sess session.Stream, appCursor, bracketedPaste bool) bool {
	sent := false
	writeBytes := func(b []byte) {
		_, _ = sess.Write(b)
		sent = true
	}

	ctrlHeld := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shiftHeld := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	leftAlt := rl.IsKeyDown(rl.KeyLeftAlt)
	// AltGr is reported by GLFW/Raylib as the right Alt key. It is a compose
	// modifier, so it must never turn characters into Meta (ESC-prefixed)
	// sequences.
	rightAlt := rl.IsKeyDown(rl.KeyRightAlt)
	altHeld := leftAlt || rightAlt
	metaHeld := leftAlt && !rightAlt

	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyV) {
		if text := rl.GetClipboardText(); text != "" {
			if bracketedPaste {
				text = strings.ReplaceAll(text, "\x1b[201~", "")
				writeBytes([]byte("\x1b[200~" + text + "\x1b[201~"))
			} else {
				writeBytes([]byte(text))
			}
		}
		return sent
	}

	if !ctrlHeld {
		for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
			writeRune(sess, key, metaHeld)
			sent = true
		}
	}

	if ctrlHeld && !shiftHeld && !altHeld {
		for keyCode := int32(rl.KeyA); keyCode <= int32(rl.KeyZ); keyCode++ {
			if keyPressed(keyCode) {
				ctrlByte := byte(keyCode - int32(rl.KeyA) + 1)
				writeBytes([]byte{ctrlByte})
			}
		}
		if keyPressed(rl.KeySpace) {
			writeBytes([]byte{0x00})
		}
		if keyPressed(rl.KeyLeftBracket) {
			writeBytes([]byte{0x1b})
		}
		if keyPressed(rl.KeyBackSlash) {
			writeBytes([]byte{0x1c})
		}
		if keyPressed(rl.KeyRightBracket) {
			writeBytes([]byte{0x1d})
		}
	}

	arrowPrefix := "["
	if appCursor && !ctrlHeld {
		arrowPrefix = "O"
	}
	if ctrlHeld && !shiftHeld && !altHeld {
		if keyPressed(rl.KeyUp) {
			writeBytes([]byte("\x1b[1;5A"))
		}
		if keyPressed(rl.KeyDown) {
			writeBytes([]byte("\x1b[1;5B"))
		}
		if keyPressed(rl.KeyRight) {
			writeBytes([]byte("\x1b[1;5C"))
		}
		if keyPressed(rl.KeyLeft) {
			writeBytes([]byte("\x1b[1;5D"))
		}
	} else if !ctrlHeld {
		if keyPressed(rl.KeyUp) {
			writeBytes([]byte("\x1b" + arrowPrefix + "A"))
		}
		if keyPressed(rl.KeyDown) {
			writeBytes([]byte("\x1b" + arrowPrefix + "B"))
		}
		if keyPressed(rl.KeyRight) {
			writeBytes([]byte("\x1b" + arrowPrefix + "C"))
		}
		if keyPressed(rl.KeyLeft) {
			writeBytes([]byte("\x1b" + arrowPrefix + "D"))
		}
	}

	if !ctrlHeld {
		if keyPressed(rl.KeyEnter) || keyPressed(rl.KeyKpEnter) {
			if metaHeld {
				writeBytes([]byte("\x1b\r"))
			} else {
				writeBytes([]byte{'\r'})
			}
		}
		if keyPressed(rl.KeyBackspace) {
			if metaHeld {
				writeBytes([]byte{0x1b, 0x7f})
			} else {
				writeBytes([]byte{0x7f})
			}
		}
		if keyPressed(rl.KeyTab) {
			if shiftHeld {
				writeBytes([]byte("\x1b[Z"))
			} else {
				writeBytes([]byte{'\t'})
			}
		}
		if keyPressed(rl.KeyEscape) {
			writeBytes([]byte{0x1b})
		}
	}

	homeSeq := "\x1b[H"
	endSeq := "\x1b[F"
	if appCursor {
		homeSeq = "\x1bOH"
		endSeq = "\x1bOF"
	}
	if keyPressed(rl.KeyHome) {
		writeBytes([]byte(homeSeq))
	}
	if keyPressed(rl.KeyEnd) {
		writeBytes([]byte(endSeq))
	}

	otherKeys := [16]struct {
		key int32
		seq string
	}{
		{rl.KeyInsert, "\x1b[2~"},
		{rl.KeyDelete, "\x1b[3~"},
		{rl.KeyPageUp, "\x1b[5~"},
		{rl.KeyPageDown, "\x1b[6~"},
		{rl.KeyF1, "\x1bOP"},
		{rl.KeyF2, "\x1bOQ"},
		{rl.KeyF3, "\x1bOR"},
		{rl.KeyF4, "\x1bOS"},
		{rl.KeyF5, "\x1b[15~"},
		{rl.KeyF6, "\x1b[17~"},
		{rl.KeyF7, "\x1b[18~"},
		{rl.KeyF8, "\x1b[19~"},
		{rl.KeyF9, "\x1b[20~"},
		{rl.KeyF10, "\x1b[21~"},
		{rl.KeyF11, "\x1b[23~"},
		{rl.KeyF12, "\x1b[24~"},
	}

	for _, item := range otherKeys {
		if keyPressed(item.key) {
			writeBytes([]byte(item.seq))
		}
	}
	return sent
}
