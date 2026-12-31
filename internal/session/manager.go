package session

import (
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/crypto/ssh"
)

const scrollbackLimit = 256 * 1024

// Session 一条可读写的终端会话。
type Session struct {
	ID       string
	Kind     string
	HostID   string
	Title    string
	WindowID string
	Cols     int
	Rows     int

	write  func([]byte) error
	resize func(cols, rows int) error
	close  func() error
	client *ssh.Client

	mu         sync.Mutex
	scrollback []byte
	closed     bool
}

// HostKeyPrompt 主机指纹确认请求。
type HostKeyPrompt struct {
	PromptID    string `json:"prompt_id"`
	HostID      string `json:"host_id"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
	KeyType     string `json:"key_type"`
	Mismatch    bool   `json:"mismatch"`
}

// Manager 管理会话、窗口流和指纹确认。
type Manager struct {
	mu          sync.RWMutex
	sessions    map[string]*Session
	streams     map[string]*application.StreamConn
	prompts     map[string]chan bool
	app         *application.App
	hostKeyOpen func(HostKeyPrompt)
}

// NewManager 创建会话管理器。
func NewManager() *Manager {
	return &Manager{
		sessions: map[string]*Session{},
		streams:  map[string]*application.StreamConn{},
		prompts:  map[string]chan bool{},
	}
}

// SetApp 注入应用实例。
func (m *Manager) SetApp(app *application.App) {
	m.app = app
}

// SetHostKeyOpen 注入指纹确认窗口打开函数。
func (m *Manager) SetHostKeyOpen(fn func(HostKeyPrompt)) {
	m.hostKeyOpen = fn
}

// BindStream 绑定窗口终端流。
func (m *Manager) BindStream(windowID string, conn *application.StreamConn) {
	m.mu.Lock()
	m.streams[windowID] = conn
	m.mu.Unlock()
}

// UnbindStream 窗口流断开时解除绑定。
func (m *Manager) UnbindStream(windowID string, conn *application.StreamConn) {
	m.mu.Lock()
	if current, ok := m.streams[windowID]; ok && current == conn {
		delete(m.streams, windowID)
	}
	m.mu.Unlock()
}

// AddSSH 注册仅持有 SSH 客户端的会话，供 SFTP 复用连接。
func (m *Manager) AddSSH(sess *Session) {
	m.mu.Lock()
	m.sessions[sess.ID] = sess
	m.mu.Unlock()
}

// Add 注册会话并启动输出泵。
func (m *Manager) Add(sess *Session, reader io.Reader) {
	if sess.Cols <= 0 {
		sess.Cols = 80
	}
	if sess.Rows <= 0 {
		sess.Rows = 24
	}
	m.mu.Lock()
	m.sessions[sess.ID] = sess
	m.mu.Unlock()
	go m.pump(sess, reader)
}

func (m *Manager) pump(sess *Session, reader io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			sess.appendScrollback(chunk)
			m.emitData(sess, chunk)
		}
		if err != nil {
			m.Close(sess.ID)
			if m.app != nil {
				m.app.Event.Emit("session:closed", map[string]string{
					"session_id": sess.ID,
					"reason":     "disconnected",
				})
			}
			return
		}
	}
}

func (s *Session) appendScrollback(chunk []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scrollback = append(s.scrollback, chunk...)
	if len(s.scrollback) > scrollbackLimit {
		s.scrollback = append([]byte(nil), s.scrollback[len(s.scrollback)-scrollbackLimit:]...)
	}
}

func (m *Manager) emitData(sess *Session, chunk []byte) {
	m.mu.RLock()
	conn := m.streams[sess.WindowID]
	m.mu.RUnlock()
	if conn == nil {
		return
	}
	frame := EncodeFrame(FrameData, sess.ID, chunk)
	_ = conn.Send(frame)
}

// Get 读取会话。
func (m *Manager) Get(id string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[id]
	return sess, ok
}

// Scrollback 返回会话当前滚动缓冲副本，供助手查看屏幕内容。
func (m *Manager) Scrollback(id string) []byte {
	sess, ok := m.Get(id)
	if !ok || sess == nil {
		return nil
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return append([]byte(nil), sess.scrollback...)
}

// Client 返回 SSH 客户端，供 SFTP 复用。
func (m *Manager) Client(id string) (*ssh.Client, error) {
	sess, ok := m.Get(id)
	if !ok || sess.client == nil {
		return nil, fmt.Errorf("SSH 会话不存在")
	}
	return sess.client, nil
}

// FindSSHByHost 查找某主机仍存活的 SSH 会话。
func (m *Manager) FindSSHByHost(hostID string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, sess := range m.sessions {
		if sess.HostID == hostID && sess.client != nil && !sess.closed {
			return sess
		}
	}
	return nil
}

// Write 向会话写入输入。
func (m *Manager) Write(id string, payload []byte) error {
	sess, ok := m.Get(id)
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	if sess.write == nil {
		return nil
	}
	return sess.write(payload)
}

// Resize 调整会话终端尺寸。
func (m *Manager) Resize(id string, cols, rows int) error {
	sess, ok := m.Get(id)
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	if cols <= 0 || rows <= 0 {
		return nil
	}
	sess.Cols = cols
	sess.Rows = rows
	if sess.resize == nil {
		return nil
	}
	return sess.resize(cols, rows)
}

// Attach 将会话挂到指定窗口，并回放滚动缓冲。
func (m *Manager) Attach(id, windowID string) error {
	sess, ok := m.Get(id)
	if !ok {
		return fmt.Errorf("会话不存在")
	}
	sess.WindowID = windowID
	sess.mu.Lock()
	replay := append([]byte(nil), sess.scrollback...)
	sess.mu.Unlock()
	if len(replay) > 0 {
		m.emitData(sess, replay)
	}
	return nil
}

// Move 把会话迁到另一个窗口。
func (m *Manager) Move(id, windowID string) error {
	return m.Attach(id, windowID)
}

// Close 关闭并移除会话。
func (m *Manager) Close(id string) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok || sess == nil {
		return
	}
	sess.mu.Lock()
	already := sess.closed
	sess.closed = true
	sess.mu.Unlock()
	if already {
		return
	}
	if sess.close != nil {
		_ = sess.close()
	}
}

// CloseWindow 关闭属于该窗口的全部会话。
func (m *Manager) CloseWindow(windowID string) {
	m.mu.RLock()
	ids := make([]string, 0)
	for _, sess := range m.sessions {
		if sess.WindowID == windowID {
			ids = append(ids, sess.ID)
		}
	}
	m.mu.RUnlock()
	for _, id := range ids {
		m.Close(id)
	}
}

// WaitHostKey 登记指纹确认等待。
func (m *Manager) WaitHostKey(prompt HostKeyPrompt) bool {
	// 1. 登记等待通道并通知前端弹窗
	// 2. 等待用户确认或超时拒绝
	// 3. 清理登记并返回结果
	ch := make(chan bool, 1)
	m.mu.Lock()
	m.prompts[prompt.PromptID] = ch
	m.mu.Unlock()
	if m.hostKeyOpen != nil {
		m.hostKeyOpen(prompt)
	} else if m.app != nil {
		m.app.Event.Emit("hostkey:prompt", prompt)
	}
	var accepted bool
	select {
	case accepted = <-ch:
	case <-time.After(2 * time.Minute):
		accepted = false
	}
	m.mu.Lock()
	delete(m.prompts, prompt.PromptID)
	m.mu.Unlock()
	return accepted
}

// ResolveHostKey 前端确认或拒绝主机指纹。
func (m *Manager) ResolveHostKey(promptID string, accept bool) {
	m.mu.Lock()
	ch := m.prompts[promptID]
	m.mu.Unlock()
	if ch != nil {
		ch <- accept
	}
}

// HandleStream 处理窗口终端流。
func (m *Manager) HandleStream(conn *application.StreamConn) {
	defer conn.Close()
	windowID := "main"
	if win := conn.Window(); win != nil && win.Name() != "" {
		windowID = win.Name()
	}
	m.BindStream(windowID, conn)
	defer m.UnbindStream(windowID, conn)

	for {
		raw, err := conn.Receive()
		if err != nil {
			return
		}
		kind, sessionID, payload, decErr := DecodeFrame(raw)
		if decErr != nil {
			continue
		}
		switch kind {
		case FrameAttach:
			_ = m.Attach(sessionID, windowID)
		case FrameData:
			_ = m.Write(sessionID, payload)
		case FrameResize:
			if len(payload) >= 4 {
				cols := int(payload[0])<<8 | int(payload[1])
				rows := int(payload[2])<<8 | int(payload[3])
				_ = m.Resize(sessionID, cols, rows)
			}
		}
	}
}
