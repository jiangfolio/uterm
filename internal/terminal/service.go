package terminal

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"uterm/internal/host"
	"uterm/internal/ids"
	"uterm/internal/knownhost"
	"uterm/internal/session"
	"uterm/internal/store"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// OpenResult 打开会话后的返回值。
type OpenResult struct {
	SessionID string `json:"session_id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	HostID    string `json:"host_id"`
}

// TestRequest 用当前编辑内容测试 SSH 连接。
type TestRequest struct {
	ID             string `json:"id"`
	Address        string `json:"address"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	AuthType       string `json:"auth_type"`
	PrivateKeyPath string `json:"private_key_path"`
	Password       string `json:"password"`
	Passphrase     string `json:"passphrase"`
}

// Service 终端会话服务。
type Service struct {
	store   *store.Store
	hosts   *host.Service
	secret  func(string) (string, string, error)
	manager *session.Manager
	app     *application.App
}

// NewService 创建终端服务。
func NewService(st *store.Store, hosts *host.Service, manager *session.Manager) *Service {
	return &Service{store: st, hosts: hosts, secret: host.SecretFunc(hosts), manager: manager}
}

// SetApp 注入应用实例。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// OpenLocal 打开本地 shell 会话。
func (s *Service) OpenLocal(windowID string, cols, rows int) (OpenResult, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	pty, err := startLocalPTY(cols, rows)
	if err != nil {
		return OpenResult{}, fmt.Errorf("无法启动本地终端")
	}
	id := ids.New()
	sess := session.New(session.Options{
		ID:       id,
		Kind:     "local",
		Title:    "Local Terminal",
		WindowID: windowID,
		Cols:     cols,
		Rows:     rows,
		Write:    func(p []byte) error { _, err := pty.Write(p); return err },
		Resize:   pty.Resize,
		Close:    pty.Close,
	})
	s.manager.Add(sess, pty)
	return OpenResult{SessionID: id, Title: sess.Title, Kind: sess.Kind}, nil
}

// OpenSSH 按主机 ID 建立 SSH 终端会话。
func (s *Service) OpenSSH(hostID, windowID string, cols, rows int) (OpenResult, error) {
	// 1. 读取主机与解密凭据
	// 2. 建立 SSH 连接并校验主机指纹
	// 3. 申请彩色 PTY，并尽量带上 COLORTERM
	// 4. 启动 shell 并注册会话
	client, item, err := s.DialHost(hostID)
	if err != nil {
		return OpenResult{}, err
	}
	sshSession, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return OpenResult{}, fmt.Errorf("无法创建 SSH 会话")
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sshSession.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		return OpenResult{}, fmt.Errorf("无法申请远程 PTY")
	}
	// 远程 sshd 未放行 COLORTERM 时忽略，TERM 已由 PTY 请求带上
	_ = sshSession.Setenv("COLORTERM", "truecolor")
	_ = sshSession.Setenv("CLICOLOR", "1")
	stdin, err := sshSession.StdinPipe()
	if err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		return OpenResult{}, err
	}
	stdout, err := sshSession.StdoutPipe()
	if err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		return OpenResult{}, err
	}
	if err := sshSession.Shell(); err != nil {
		_ = sshSession.Close()
		_ = client.Close()
		return OpenResult{}, fmt.Errorf("无法启动远程 shell")
	}

	id := ids.New()
	title := hostTitle(item)
	sess := session.New(session.Options{
		ID:       id,
		Kind:     "ssh",
		HostID:   item.ID,
		Title:    title,
		WindowID: windowID,
		Cols:     cols,
		Rows:     rows,
		Write: func(p []byte) error {
			_, err := stdin.Write(p)
			return err
		},
		Resize: func(c, r int) error {
			return sshSession.WindowChange(r, c)
		},
		Close: func() error {
			_ = stdin.Close()
			_ = sshSession.Close()
			return client.Close()
		},
		Client: client,
	})
	s.manager.Add(sess, stdout)
	_ = s.store.TouchHost(item.ID)
	if s.app != nil {
		s.app.Event.Emit("hosts:changed", true)
	}
	go s.rememberHostOS(item.ID, client)
	go func() {
		_ = sshSession.Wait()
		s.manager.Close(id)
	}()
	return OpenResult{SessionID: id, Title: title, Kind: "ssh", HostID: item.ID}, nil
}

// OpenSSHClient 只建立 SSH 连接，不打开交互 shell，供 SFTP 使用。
//
//wails:ignore
func (s *Service) OpenSSHClient(hostID, windowID string) (OpenResult, error) {
	client, item, err := s.DialHost(hostID)
	if err != nil {
		return OpenResult{}, err
	}
	id := ids.New()
	title := hostTitle(item)
	sess := session.New(session.Options{
		ID:       id,
		Kind:     "ssh",
		HostID:   item.ID,
		Title:    title,
		WindowID: windowID,
		Close:    client.Close,
		Client:   client,
	})
	s.manager.AddSSH(sess)
	_ = s.store.TouchHost(item.ID)
	if s.app != nil {
		s.app.Event.Emit("hosts:changed", true)
	}
	go s.rememberHostOS(item.ID, client)
	return OpenResult{SessionID: id, Title: title, Kind: "ssh", HostID: item.ID}, nil
}

// DialHost 按主机配置建立 SSH 客户端。
//
//wails:ignore
func (s *Service) DialHost(hostID string) (*ssh.Client, store.Host, error) {
	item, err := s.store.GetHost(hostID)
	if err != nil {
		return nil, store.Host{}, err
	}
	password, passphrase, err := s.secret(hostID)
	if err != nil {
		return nil, store.Host{}, fmt.Errorf("无法读取主机凭据")
	}
	client, err := s.dial(item, password, passphrase)
	if err != nil {
		return nil, store.Host{}, err
	}
	return client, item, nil
}

// TestConnection 按当前表单拨号验证认证，成功后立即断开，不打开终端。
func (s *Service) TestConnection(req TestRequest) error {
	// 1. 校验地址、端口和用户名
	// 2. 表单未填密码时，已保存主机回退到本地凭据
	// 3. 建立 SSH 后立刻关闭，不创建会话
	req.Address = strings.TrimSpace(req.Address)
	req.Username = strings.TrimSpace(req.Username)
	req.PrivateKeyPath = strings.TrimSpace(req.PrivateKeyPath)
	if req.Address == "" || req.Username == "" {
		return fmt.Errorf("地址和用户名不能为空")
	}
	if req.Port <= 0 {
		req.Port = 22
	}
	if req.Port > 65535 {
		return fmt.Errorf("端口无效")
	}
	if req.AuthType == "" {
		req.AuthType = "password"
	}
	password := req.Password
	passphrase := req.Passphrase
	if req.ID != "" && (password == "" || passphrase == "") {
		savedPassword, savedPassphrase, err := s.secret(req.ID)
		if err != nil {
			return fmt.Errorf("无法读取主机凭据")
		}
		if password == "" {
			password = savedPassword
		}
		if passphrase == "" {
			passphrase = savedPassphrase
		}
	}
	item := store.Host{
		ID:             req.ID,
		Address:        req.Address,
		Port:           req.Port,
		Username:       req.Username,
		AuthType:       req.AuthType,
		PrivateKeyPath: req.PrivateKeyPath,
	}
	client, err := s.dial(item, password, passphrase)
	if err != nil {
		return err
	}
	_ = client.Close()
	return nil
}

// Reconnect 关闭旧会话并按原类型重新打开。
func (s *Service) Reconnect(sessionID, hostID, windowID string, cols, rows int) (OpenResult, error) {
	// 1. 关闭仍存活的旧会话
	// 2. 有主机 ID 则重连 SSH，否则重开本地终端
	if sessionID != "" {
		s.manager.Close(sessionID)
	}
	if hostID != "" {
		return s.OpenSSH(hostID, windowID, cols, rows)
	}
	return s.OpenLocal(windowID, cols, rows)
}

func (s *Service) dial(item store.Host, password, passphrase string) (*ssh.Client, error) {
	auth, err := buildAuth(item, password, passphrase)
	if err != nil {
		return nil, err
	}
	config := &ssh.ClientConfig{
		User:            item.Username,
		Auth:            auth,
		HostKeyCallback: knownhost.Callback(s.store, s.manager, item),
		Timeout:         15 * time.Second,
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoED25519,
			ssh.KeyAlgoECDSA256,
			ssh.KeyAlgoECDSA384,
			ssh.KeyAlgoECDSA521,
			ssh.KeyAlgoRSASHA256,
			ssh.KeyAlgoRSASHA512,
			ssh.KeyAlgoRSA,
		},
	}
	addr := net.JoinHostPort(item.Address, fmt.Sprintf("%d", item.Port))
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("SSH 连接失败: %v", err)
	}
	return client, nil
}

func hostTitle(item store.Host) string {
	if item.Name != "" {
		return item.Name
	}
	return item.Username + "@" + item.Address
}

func buildAuth(item store.Host, password, passphrase string) ([]ssh.AuthMethod, error) {
	methods := make([]ssh.AuthMethod, 0, 3)
	switch item.AuthType {
	case "password":
		if password == "" {
			return nil, fmt.Errorf("未保存密码，请先编辑主机")
		}
		methods = append(methods, ssh.Password(password))
	case "private_key":
		signer, err := loadPrivateKey(item.PrivateKeyPath, passphrase)
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.PublicKeys(signer))
	default:
		if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
			conn, err := net.Dial("unix", sock)
			if err == nil {
				methods = append(methods, ssh.PublicKeysCallback(agent.NewClient(conn).Signers))
			}
		}
		if item.PrivateKeyPath != "" {
			if signer, err := loadPrivateKey(item.PrivateKeyPath, passphrase); err == nil {
				methods = append(methods, ssh.PublicKeys(signer))
			}
		}
		if password != "" {
			methods = append(methods, ssh.Password(password))
		}
		if len(methods) == 0 {
			return nil, fmt.Errorf("没有可用的 SSH 认证方式")
		}
	}
	return methods, nil
}

func loadPrivateKey(path, passphrase string) (ssh.Signer, error) {
	if path == "" {
		return nil, fmt.Errorf("未指定私钥路径")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取私钥文件")
	}
	if passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
	}
	signer, err := ssh.ParsePrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("无法解析私钥")
	}
	return signer, nil
}

// CloseSession 关闭会话。
func (s *Service) CloseSession(sessionID string) {
	s.manager.Close(sessionID)
}

// ResolveHostKey 处理前端指纹确认结果。
func (s *Service) ResolveHostKey(promptID string, accept bool) {
	s.manager.ResolveHostKey(promptID, accept)
}
