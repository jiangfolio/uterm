package session

import "golang.org/x/crypto/ssh"

// Options 创建会话时的回调集合。
type Options struct {
	ID       string
	Kind     string
	HostID   string
	Title    string
	WindowID string
	Cols     int
	Rows     int
	Write    func([]byte) error
	Resize   func(cols, rows int) error
	Close    func() error
	Client   *ssh.Client
}

// New 按回调创建会话实例。
func New(opts Options) *Session {
	return &Session{
		ID:       opts.ID,
		Kind:     opts.Kind,
		HostID:   opts.HostID,
		Title:    opts.Title,
		WindowID: opts.WindowID,
		Cols:     opts.Cols,
		Rows:     opts.Rows,
		write:    opts.Write,
		resize:   opts.Resize,
		close:    opts.Close,
		client:   opts.Client,
	}
}

// SetClient 绑定 SSH 客户端，供 SFTP 复用同一连接。
func (s *Session) SetClient(client *ssh.Client) {
	s.client = client
}
