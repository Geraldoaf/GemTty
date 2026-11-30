package terminal

import (
	"gemtty/internal/session"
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

// HandleInput captura o teclado da Raylib e envia os bytes correspondentes para a sessão.
func HandleInput(sess session.Stream, appCursor bool) {
	ctrlHeld := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shiftHeld := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	altHeld := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)

	// 1. Ctrl + Shift + V -> Colar do clipboard
	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyV) {
		if text := rl.GetClipboardText(); text != "" {
			_, _ = sess.Write([]byte(text))
		}
		return
	}

	// 2. Caracteres normais e Alt + caractere
	if !ctrlHeld {
		for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
			writeRune(sess, key, altHeld)
		}
	}

	// 3. Ctrl + [A-Z] (ignora se Shift estiver pressionado, reservado para atalhos da UI)
	if ctrlHeld && !shiftHeld && !altHeld {
		for keyCode := int32(rl.KeyA); keyCode <= int32(rl.KeyZ); keyCode++ {
			if keyPressed(keyCode) {
				ctrlByte := byte(keyCode - int32(rl.KeyA) + 1)
				_, _ = sess.Write([]byte{ctrlByte})
			}
		}
		if keyPressed(rl.KeySpace) {
			_, _ = sess.Write([]byte{0x00})
		}
		if keyPressed(rl.KeyLeftBracket) {
			_, _ = sess.Write([]byte{0x1b})
		}
		if keyPressed(rl.KeyBackSlash) {
			_, _ = sess.Write([]byte{0x1c})
		}
		if keyPressed(rl.KeyRightBracket) {
			_, _ = sess.Write([]byte{0x1d})
		}
	}

	// 4. Setas (suporta modo AppCursor para vim/less/htop e Ctrl+Seta para pular palavras)
	arrowPrefix := "["
	if appCursor && !ctrlHeld {
		arrowPrefix = "O"
	}
	if ctrlHeld && !shiftHeld && !altHeld {
		if keyPressed(rl.KeyUp) {
			_, _ = sess.Write([]byte("\x1b[1;5A"))
		}
		if keyPressed(rl.KeyDown) {
			_, _ = sess.Write([]byte("\x1b[1;5B"))
		}
		if keyPressed(rl.KeyRight) {
			_, _ = sess.Write([]byte("\x1b[1;5C"))
		}
		if keyPressed(rl.KeyLeft) {
			_, _ = sess.Write([]byte("\x1b[1;5D"))
		}
	} else if !ctrlHeld {
		if keyPressed(rl.KeyUp) {
			_, _ = sess.Write([]byte("\x1b" + arrowPrefix + "A"))
		}
		if keyPressed(rl.KeyDown) {
			_, _ = sess.Write([]byte("\x1b" + arrowPrefix + "B"))
		}
		if keyPressed(rl.KeyRight) {
			_, _ = sess.Write([]byte("\x1b" + arrowPrefix + "C"))
		}
		if keyPressed(rl.KeyLeft) {
			_, _ = sess.Write([]byte("\x1b" + arrowPrefix + "D"))
		}
	}

	// 5. Teclas especiais com repetição
	if !ctrlHeld {
		if keyPressed(rl.KeyEnter) || keyPressed(rl.KeyKpEnter) {
			if altHeld {
				_, _ = sess.Write([]byte("\x1b\r"))
			} else {
				_, _ = sess.Write([]byte{'\r'})
			}
		}
		if keyPressed(rl.KeyBackspace) {
			if altHeld {
				_, _ = sess.Write([]byte{0x1b, 0x7f})
			} else {
				_, _ = sess.Write([]byte{0x7f})
			}
		}
		if keyPressed(rl.KeyTab) {
			if shiftHeld {
				_, _ = sess.Write([]byte("\x1b[Z"))
			} else {
				_, _ = sess.Write([]byte{'\t'})
			}
		}
		if keyPressed(rl.KeyEscape) {
			_, _ = sess.Write([]byte{0x1b})
		}
	}

	// 6. Navegação estendida e teclas de função (F1-F12)
	homeSeq := "\x1b[H"
	endSeq := "\x1b[F"
	if appCursor {
		homeSeq = "\x1bOH"
		endSeq = "\x1bOF"
	}
	if keyPressed(rl.KeyHome) {
		_, _ = sess.Write([]byte(homeSeq))
	}
	if keyPressed(rl.KeyEnd) {
		_, _ = sess.Write([]byte(endSeq))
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
			_, _ = sess.Write([]byte(item.seq))
		}
	}
}
