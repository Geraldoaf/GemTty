package session

import (
	"fmt"
	"io"
)

type Kind string

const (
	KindLocal Kind = "local"
	KindSSH   Kind = "ssh"
)

// Options configura a abertura de qualquer sessão (PTY local ou SSH).
type Options struct {
	Kind    Kind
	Rows    int
	Cols    int
	Shell   string
	WorkDir string

	// Campos futuros para sessões SSH
	Host     string
	Port     int
	User     string
	Password string
	KeyPath  string
}

// Stream representa qualquer conexão de terminal (PTY local ou sessão SSH).
type Stream interface {
	io.ReadWriteCloser
	Resize(rows, cols int) error
	Title() string
	WorkingDir() string
}

// Open abre uma nova sessão de acordo com Options.Kind.
func Open(opts Options) (Stream, error) {
	switch opts.Kind {
	case "", KindLocal:
		return newLocalSession(opts.Rows, opts.Cols, opts.Shell, opts.WorkDir)
	case KindSSH:
		return nil, fmt.Errorf("sessões SSH ainda não implementadas")
	default:
		return nil, fmt.Errorf("tipo de sessão desconhecido: %s", opts.Kind)
	}
}
