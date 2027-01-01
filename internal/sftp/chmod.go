package sftp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const chmodSudoTimeout = 30 * time.Second

// ChmodLocal 修改本地文件或目录权限。
func (s *Service) ChmodLocal(targets []string, mode int, recursive bool) error {
	// 1. 校验权限值和目标列表，空列表直接返回
	// 2. 逐个规范化路径并改权限；目录可按选项递归
	// 3. 任一目标失败立即返回，避免部分成功却报整体成功
	perm, err := unixFileMode(mode)
	if err != nil {
		return err
	}
	paths := uniqueNonEmpty(targets)
	if len(paths) == 0 {
		return nil
	}
	for _, target := range paths {
		if err := chmodLocalOne(target, perm, recursive); err != nil {
			return err
		}
	}
	return nil
}

// ChmodRemote 修改远端文件或目录权限。sudo 为真时改走远端 sudo chmod。
func (s *Service) ChmodRemote(clientID string, targets []string, mode int, recursive, sudo bool, password string) error {
	// 1. 校验连接、权限值和目标路径
	// 2. 普通路径走 SFTP chmod；需要提权时再走 sudo，密码只写标准输入
	// 3. 权限不足或需要 sudo 密码时返回明确错误，供前端弹窗处理
	item, err := s.remote(clientID)
	if err != nil {
		return err
	}
	perm, err := unixFileMode(mode)
	if err != nil {
		return err
	}
	paths := uniqueNonEmpty(targets)
	if len(paths) == 0 {
		return nil
	}
	cleaned := make([]string, 0, len(paths))
	for _, target := range paths {
		cleaned = append(cleaned, cleanRemotePath(target))
	}
	if sudo {
		return s.chmodRemoteSudo(item, cleaned, perm, recursive, password)
	}
	for _, target := range cleaned {
		if err := chmodRemoteOne(item.client, target, perm, recursive); err != nil {
			if isPermissionDenied(err) {
				return fmt.Errorf("权限不足")
			}
			return err
		}
	}
	return nil
}

// chmodRemoteSudo 通过 SSH 执行 sudo chmod，密码不进入命令行和日志。
func (s *Service) chmodRemoteSudo(item *remoteClient, targets []string, mode os.FileMode, recursive bool, password string) error {
	// 1. 取出当前 SFTP 对应的 SSH 客户端
	// 2. 拼出带引号的 chmod 命令，路径一律单引号包裹
	// 3. 无密码时先试 sudo -n；有密码时经 stdin 交给 sudo -S
	if item == nil {
		return fmt.Errorf("SFTP 未连接")
	}
	client, err := s.manager.Client(item.session)
	if err != nil || client == nil {
		return fmt.Errorf("无法提升权限")
	}
	cmd := sudoChmodCommand(targets, mode, recursive, password == "")
	out, runErr := runSSHSudo(client, cmd, password, chmodSudoTimeout)
	if runErr == nil {
		return nil
	}
	return classifySudoError(out, runErr, password == "")
}

func chmodLocalOne(target string, mode os.FileMode, recursive bool) error {
	abs, err := filepath.Abs(strings.TrimSpace(target))
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	info, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("本地文件不存在")
		}
		return fmt.Errorf("无法修改本地权限")
	}
	if err := os.Chmod(abs, mode); err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("权限不足")
		}
		return fmt.Errorf("无法修改本地权限")
	}
	if !recursive || !localIsDir(abs, info) {
		return nil
	}
	walkRoot := abs
	if info.Mode()&os.ModeSymlink != 0 {
		real, evalErr := filepath.EvalSymlinks(abs)
		if evalErr != nil || real == "" {
			return fmt.Errorf("无法修改本地权限")
		}
		walkRoot = real
	}
	return filepath.WalkDir(walkRoot, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("无法修改本地权限")
		}
		if current == walkRoot {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if err := os.Chmod(current, mode); err != nil {
			if os.IsPermission(err) {
				return fmt.Errorf("权限不足")
			}
			return fmt.Errorf("无法修改本地权限")
		}
		return nil
	})
}

func chmodRemoteOne(client *sftp.Client, target string, mode os.FileMode, recursive bool) error {
	if client == nil {
		return fmt.Errorf("SFTP 未连接")
	}
	info, err := client.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("远端文件不存在")
		}
		return fmt.Errorf("无法修改远端权限")
	}
	if err := client.Chmod(target, mode); err != nil {
		if isPermissionDenied(err) {
			return err
		}
		return fmt.Errorf("无法修改远端权限")
	}
	if !recursive || !remoteIsDir(client, target, info) {
		return nil
	}
	var walk func(current, rel string) error
	walk = func(current, rel string) error {
		if rel != "" && !safeRel(rel) {
			return fmt.Errorf("传输路径无效")
		}
		entries, readErr := client.ReadDir(current)
		if readErr != nil {
			return fmt.Errorf("无法修改远端权限")
		}
		for _, child := range entries {
			name := child.Name()
			if name == "." || name == ".." {
				continue
			}
			childPath := path.Join(current, name)
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			if child.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if err := client.Chmod(childPath, mode); err != nil {
				return err
			}
			if remoteIsDir(client, childPath, child) {
				if err := walk(childPath, childRel); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(target, "")
}

func unixFileMode(mode int) (os.FileMode, error) {
	if mode < 0 || mode > 0o7777 {
		return 0, fmt.Errorf("权限值无效")
	}
	out := os.FileMode(mode & 0o777)
	if mode&0o4000 != 0 {
		out |= os.ModeSetuid
	}
	if mode&0o2000 != 0 {
		out |= os.ModeSetgid
	}
	if mode&0o1000 != 0 {
		out |= os.ModeSticky
	}
	return out, nil
}

func unixModeBits(mode os.FileMode) int {
	bits := int(mode.Perm())
	if mode&os.ModeSetuid != 0 {
		bits |= 0o4000
	}
	if mode&os.ModeSetgid != 0 {
		bits |= 0o2000
	}
	if mode&os.ModeSticky != 0 {
		bits |= 0o1000
	}
	return bits
}

func sudoChmodCommand(targets []string, mode os.FileMode, recursive, nopass bool) string {
	parts := []string{"sudo"}
	if nopass {
		parts = append(parts, "-n")
	} else {
		parts = append(parts, "-S", "-p", "''")
	}
	parts = append(parts, "chmod")
	if recursive {
		parts = append(parts, "-R")
	}
	parts = append(parts, fmt.Sprintf("%04o", unixModeBits(mode)), "--")
	for _, target := range targets {
		parts = append(parts, shellQuote(target))
	}
	return strings.Join(parts, " ")
}

func runSSHSudo(client *ssh.Client, command, password string, timeout time.Duration) (string, error) {
	if client == nil || strings.TrimSpace(command) == "" {
		return "", fmt.Errorf("无法提升权限")
	}
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("无法提升权限")
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("无法提升权限")
	}
	var output strings.Builder
	session.Stdout = &output
	session.Stderr = &output
	if err := session.Start(command); err != nil {
		_ = stdin.Close()
		return "", fmt.Errorf("无法提升权限")
	}
	if password != "" {
		_, _ = io.WriteString(stdin, password+"\n")
	}
	_ = stdin.Close()
	done := make(chan error, 1)
	go func() {
		done <- session.Wait()
	}()
	select {
	case waitErr := <-done:
		return output.String(), waitErr
	case <-time.After(timeout):
		_ = session.Close()
		return output.String(), fmt.Errorf("无法提升权限")
	}
}

func classifySudoError(output string, runErr error, nopass bool) error {
	text := strings.ToLower(output)
	if strings.Contains(text, "a password is required") || strings.Contains(text, "password is required") || strings.Contains(text, "需要密码") || strings.Contains(text, "no password was provided") {
		return fmt.Errorf("需要sudo密码")
	}
	if strings.Contains(text, "sorry, try again") || strings.Contains(text, "incorrect password") || strings.Contains(text, "authentication failure") || strings.Contains(text, "对不起，请重试") || strings.Contains(text, "密码不正确") {
		return fmt.Errorf("密码错误")
	}
	if strings.Contains(text, "not in the sudoers") || strings.Contains(text, "not allowed to execute") || strings.Contains(text, "不在 sudoers") {
		return fmt.Errorf("当前用户不能使用 sudo")
	}
	if nopass && (strings.Contains(text, "a terminal is required") || strings.Contains(text, "no tty") || strings.Contains(text, "需要终端")) {
		return fmt.Errorf("需要sudo密码")
	}
	if runErr != nil {
		log.Printf("sftp sudo chmod failed err=%v", runErr)
	}
	return fmt.Errorf("无法提升权限")
}

func isPermissionDenied(err error) bool {
	if err == nil {
		return false
	}
	if os.IsPermission(err) {
		return true
	}
	var status *sftp.StatusError
	if errors.As(err, &status) && status.Code == uint32(sftp.ErrSSHFxPermissionDenied) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "permission denied") || strings.Contains(text, "access denied")
}

func uniqueNonEmpty(targets []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(targets))
	for _, target := range targets {
		text := strings.TrimSpace(target)
		if text == "" {
			continue
		}
		if strings.ContainsRune(text, 0) {
			continue
		}
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, text)
	}
	return out
}
