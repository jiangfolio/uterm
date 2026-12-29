//go:build windows

package terminal

import (
	"os"

	"github.com/UserExistsError/conpty"
)

type winPTY struct {
	cpty *conpty.ConPty
}

func startLocalPTY(cols, rows int) (localPTY, error) {
	shell := os.Getenv("COMSPEC")
	if shell == "" {
		shell = "cmd.exe"
	}
	cpty, err := conpty.Start(shell, conpty.ConPtyDimensions(cols, rows))
	if err != nil {
		return nil, err
	}
	return &winPTY{cpty: cpty}, nil
}

func (p *winPTY) Read(buf []byte) (int, error)  { return p.cpty.Read(buf) }
func (p *winPTY) Write(buf []byte) (int, error) { return p.cpty.Write(buf) }
func (p *winPTY) Resize(cols, rows int) error   { return p.cpty.Resize(cols, rows) }
func (p *winPTY) Close() error                  { return p.cpty.Close() }
