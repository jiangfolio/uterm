package sftp

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"uterm/internal/ids"
	"uterm/internal/paths"
	"uterm/internal/session"
	"uterm/internal/store"
	"uterm/internal/terminal"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const maxEditSize = 2 * 1024 * 1024

// FileContent 在线编辑读取到的文本内容。
type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// FileEntry 文件列表项。
type FileEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	IsDir   bool   `json:"is_dir"`
	ModTime string `json:"mod_time"`
}

type remoteClient struct {
	hostID  string
	session string
	client  *sftp.Client
	owned   bool
}

// Service SFTP 与本地文件服务。
type Service struct {
	store    *store.Store
	manager  *session.Manager
	terminal *terminal.Service
	app      *application.App

	mu      sync.Mutex
	clients map[string]*remoteClient
}

// NewService 创建 SFTP 服务。
func NewService(st *store.Store, manager *session.Manager, term *terminal.Service) *Service {
	return &Service{
		store:    st,
		manager:  manager,
		terminal: term,
		clients:  map[string]*remoteClient{},
	}
}

// SetApp 注入应用实例。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// LocalHome 返回本地主目录。
func (s *Service) LocalHome() string {
	return paths.HomeDir()
}

// ListLocal 列出本地目录。
func (s *Service) ListLocal(dir string, showHidden bool) ([]FileEntry, error) {
	if dir == "" {
		dir = paths.HomeDir()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("本地路径无效")
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("目录不存在")
		}
		return nil, fmt.Errorf("无法读取本地目录")
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("路径不是目录")
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, fmt.Errorf("无法读取本地目录")
	}
	out := make([]FileEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Path:    filepath.Join(abs, name),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Format("2006-01-02 15:04"),
		})
	}
	return out, nil
}

// OpenRemote 连接远端 SFTP。若已有 SSH 会话则复用。
func (s *Service) OpenRemote(hostID, windowID string) (string, error) {
	if hostID == "" {
		return "", fmt.Errorf("请选择主机")
	}
	var clientSession = s.manager.FindSSHByHost(hostID)
	owned := false
	sessionID := ""
	if clientSession == nil {
		opened, err := s.terminal.OpenSSHClient(hostID, windowID)
		if err != nil {
			return "", err
		}
		sessionID = opened.SessionID
		clientSession, _ = s.manager.Get(sessionID)
		owned = true
	} else {
		sessionID = clientSession.ID
	}
	sshClient, err := s.manager.Client(sessionID)
	if err != nil {
		return "", err
	}
	ftp, err := sftp.NewClient(sshClient)
	if err != nil {
		if owned {
			s.manager.Close(sessionID)
		}
		return "", fmt.Errorf("无法打开 SFTP")
	}
	id := ids.New()
	s.mu.Lock()
	s.clients[id] = &remoteClient{hostID: hostID, session: sessionID, client: ftp, owned: owned}
	s.mu.Unlock()
	return id, nil
}

func (s *Service) remote(id string) (*remoteClient, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.clients[id]
	if item == nil {
		return nil, fmt.Errorf("SFTP 未连接")
	}
	return item, nil
}

// RemoteHome 返回远端家目录。
func (s *Service) RemoteHome(clientID string) (string, error) {
	item, err := s.remote(clientID)
	if err != nil {
		return "", err
	}
	wd, err := item.client.Getwd()
	if err != nil {
		return "/", nil
	}
	return wd, nil
}

// ListRemote 列出远端目录。
func (s *Service) ListRemote(clientID, dir string, showHidden bool) ([]FileEntry, error) {
	item, err := s.remote(clientID)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir, _ = item.client.Getwd()
	}
	clean := path.Clean("/" + strings.TrimPrefix(dir, "/"))
	if dir == "." || dir == "" {
		clean = dir
	} else if strings.HasPrefix(dir, "/") {
		clean = path.Clean(dir)
	}
	info, err := item.client.Stat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("目录不存在")
		}
		return nil, fmt.Errorf("无法读取远端目录")
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("路径不是目录")
	}
	entries, err := item.client.ReadDir(clean)
	if err != nil {
		return nil, fmt.Errorf("无法读取远端目录")
	}
	out := make([]FileEntry, 0, len(entries))
	for _, info := range entries {
		name := info.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		out = append(out, FileEntry{
			Name:    name,
			Path:    path.Join(clean, name),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			IsDir:   info.IsDir(),
			ModTime: info.ModTime().Format("2006-01-02 15:04"),
		})
	}
	return out, nil
}

// ReadLocal 读取本地文本文件供在线编辑。
func (s *Service) ReadLocal(target string) (FileContent, error) {
	// 1. 规范化路径并确认是普通文件
	// 2. 限制大小，拒绝二进制
	// 3. 按 UTF-8 文本返回
	abs, err := filepath.Abs(target)
	if err != nil || abs == "" {
		return FileContent{}, fmt.Errorf("本地路径无效")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return FileContent{}, fmt.Errorf("本地文件不存在")
	}
	if info.IsDir() {
		return FileContent{}, fmt.Errorf("不能编辑目录")
	}
	if info.Size() > maxEditSize {
		return FileContent{}, fmt.Errorf("文件过大，无法在线编辑")
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return FileContent{}, fmt.Errorf("无法读取本地文件")
	}
	text, err := decodeEditText(raw)
	if err != nil {
		return FileContent{}, err
	}
	return FileContent{Path: abs, Content: text}, nil
}

// WriteLocal 保存本地文本文件。
func (s *Service) WriteLocal(target, content string) error {
	// 1. 规范化路径并确认目标不是目录
	// 2. 校验文本大小
	// 3. 按原权限写回，新文件用默认权限
	abs, err := filepath.Abs(target)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	if err := validateEditText(content); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, statErr := os.Stat(abs); statErr == nil {
		if info.IsDir() {
			return fmt.Errorf("不能编辑目录")
		}
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(abs, []byte(content), mode); err != nil {
		return fmt.Errorf("无法保存本地文件")
	}
	return nil
}

// ReadRemote 读取远端文本文件供在线编辑。
func (s *Service) ReadRemote(clientID, target string) (FileContent, error) {
	// 1. 确认 SFTP 连接和远端路径
	// 2. 限制大小并读取内容
	// 3. 按 UTF-8 文本返回
	item, err := s.remote(clientID)
	if err != nil {
		return FileContent{}, err
	}
	clean := cleanRemotePath(target)
	info, err := item.client.Stat(clean)
	if err != nil {
		return FileContent{}, fmt.Errorf("远端文件不存在")
	}
	if info.IsDir() {
		return FileContent{}, fmt.Errorf("不能编辑目录")
	}
	if info.Size() > maxEditSize {
		return FileContent{}, fmt.Errorf("文件过大，无法在线编辑")
	}
	file, err := item.client.Open(clean)
	if err != nil {
		return FileContent{}, fmt.Errorf("无法读取远端文件")
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxEditSize+1))
	if err != nil {
		return FileContent{}, fmt.Errorf("无法读取远端文件")
	}
	if len(raw) > maxEditSize {
		return FileContent{}, fmt.Errorf("文件过大，无法在线编辑")
	}
	text, err := decodeEditText(raw)
	if err != nil {
		return FileContent{}, err
	}
	return FileContent{Path: clean, Content: text}, nil
}

// WriteRemote 保存远端文本文件。
func (s *Service) WriteRemote(clientID, target, content string) error {
	// 1. 确认连接并规范化路径
	// 2. 校验文本大小
	// 3. 覆盖写入远端文件
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	if err := validateEditText(content); err != nil {
		return err
	}
	clean := cleanRemotePath(target)
	if info, statErr := item.client.Stat(clean); statErr == nil && info.IsDir() {
		return fmt.Errorf("不能编辑目录")
	}
	file, err := item.client.Create(clean)
	if err != nil {
		return fmt.Errorf("无法保存远端文件")
	}
	defer file.Close()
	if _, err := file.Write([]byte(content)); err != nil {
		return fmt.Errorf("无法保存远端文件")
	}
	return nil
}

func cleanRemotePath(target string) string {
	if target == "" {
		return "/"
	}
	if strings.HasPrefix(target, "/") {
		return path.Clean(target)
	}
	return path.Clean("/" + target)
}

func decodeEditText(raw []byte) (string, error) {
	if bytes.IndexByte(raw, 0) >= 0 || !utf8.Valid(raw) {
		return "", fmt.Errorf("不是可编辑的文本文件")
	}
	return string(raw), nil
}

func validateEditText(content string) error {
	if len(content) > maxEditSize {
		return fmt.Errorf("文件过大，无法在线编辑")
	}
	if strings.ContainsRune(content, 0) {
		return fmt.Errorf("不是可编辑的文本文件")
	}
	return nil
}

// MkdirLocal 创建本地目录。
func (s *Service) MkdirLocal(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// MkdirRemote 创建远端目录。
func (s *Service) MkdirRemote(clientID, dir string) error {
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	return item.client.MkdirAll(dir)
}

// RenameLocal 重命名本地文件。
func (s *Service) RenameLocal(from, to string) error {
	return os.Rename(from, to)
}

// RenameRemote 重命名远端文件。
func (s *Service) RenameRemote(clientID, from, to string) error {
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	return item.client.Rename(from, to)
}

// RemoveLocal 删除本地文件或空目录。
func (s *Service) RemoveLocal(target string) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return os.RemoveAll(target)
	}
	return os.Remove(target)
}

// RemoveRemote 删除远端文件或目录。
func (s *Service) RemoveRemote(clientID, target string) error {
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	info, err := item.client.Stat(target)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return removeRemoteAll(item.client, target)
	}
	return item.client.Remove(target)
}

func removeRemoteAll(client *sftp.Client, target string) error {
	entries, err := client.ReadDir(target)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		child := path.Join(target, entry.Name())
		if entry.IsDir() {
			if err := removeRemoteAll(client, child); err != nil {
				return err
			}
			continue
		}
		if err := client.Remove(child); err != nil {
			return err
		}
	}
	return client.RemoveDirectory(target)
}

// Upload 上传本地文件到远端。
func (s *Service) Upload(clientID, localPath, remotePath string) error {
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	return s.copyFile(localPath, remotePath, true, item)
}

// Download 下载远端文件到本地。
func (s *Service) Download(clientID, remotePath, localPath string) error {
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	return s.copyFile(remotePath, localPath, false, item)
}

func (s *Service) copyFile(src, dst string, upload bool, item *remoteClient) error {
	var reader io.ReadCloser
	var writer io.WriteCloser
	var size int64
	var err error
	if upload {
		info, statErr := os.Stat(src)
		if statErr != nil {
			return fmt.Errorf("本地文件不存在")
		}
		size = info.Size()
		reader, err = os.Open(src)
		if err != nil {
			return err
		}
		writer, err = item.client.Create(dst)
	} else {
		info, statErr := item.client.Stat(src)
		if statErr != nil {
			return fmt.Errorf("远端文件不存在")
		}
		size = info.Size()
		reader, err = item.client.Open(src)
		if err != nil {
			return err
		}
		writer, err = os.Create(dst)
	}
	if err != nil {
		if reader != nil {
			_ = reader.Close()
		}
		return err
	}
	defer reader.Close()
	defer writer.Close()

	buf := make([]byte, 32*1024)
	var written int64
	last := time.Now()
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if _, err := writer.Write(buf[:n]); err != nil {
				return err
			}
			written += int64(n)
			if s.app != nil && time.Since(last) > 150*time.Millisecond {
				s.app.Event.Emit("sftp:progress", map[string]any{
					"src":     src,
					"dst":     dst,
					"written": written,
					"total":   size,
				})
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if s.app != nil {
		s.app.Event.Emit("sftp:progress", map[string]any{
			"src":     src,
			"dst":     dst,
			"written": written,
			"total":   size,
			"done":    true,
		})
	}
	return nil
}

// CloseRemote 关闭 SFTP 客户端。若会话由 SFTP 独立创建则一并关闭。
func (s *Service) CloseRemote(clientID string) {
	s.mu.Lock()
	item := s.clients[clientID]
	delete(s.clients, clientID)
	s.mu.Unlock()
	if item == nil {
		return
	}
	_ = item.client.Close()
	if item.owned {
		s.manager.Close(item.session)
	}
}
