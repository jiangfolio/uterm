package terminal

// localPTY 本地伪终端抽象，屏蔽 Unix/Windows 差异。
type localPTY interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Resize(cols, rows int) error
	Close() error
}
