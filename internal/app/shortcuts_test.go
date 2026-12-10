package app

import (
	"testing"

	"gemtty/internal/layout"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestDirectionForKey(t *testing.T) {
	tests := []struct {
		name string
		key  int32
		want layout.Direction
	}{
		{"left arrow", rl.KeyLeft, layout.DirLeft},
		{"right arrow", rl.KeyRight, layout.DirRight},
		{"up arrow", rl.KeyUp, layout.DirUp},
		{"down arrow", rl.KeyDown, layout.DirDown},
		{"vim h", rl.KeyH, layout.DirLeft},
		{"vim l", rl.KeyL, layout.DirRight},
		{"vim k", rl.KeyK, layout.DirUp},
		{"vim j", rl.KeyJ, layout.DirDown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := directionForKey(tt.key)
			if !ok {
				t.Fatalf("directionForKey(%d) não reconheceu a tecla", tt.key)
			}
			if got != tt.want {
				t.Fatalf("directionForKey(%d) = %v, esperado %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestDirectionForKeyIgnoresOtherKeys(t *testing.T) {
	for _, key := range []int32{rl.KeyQ, rl.KeyW, rl.KeyE, rl.KeyA, rl.KeyS, rl.KeyD} {
		if _, ok := directionForKey(key); ok {
			t.Fatalf("directionForKey(%d) deveria ignorar a tecla", key)
		}
	}
}
