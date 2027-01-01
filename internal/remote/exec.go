package remote

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
)

const defaultTimeout = 20 * time.Second

var (
	idPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	imagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./:@-]{0,255}$`)
)

// ShellQuote 把单个参数包成 POSIX 单引号，避免被 shell 拆开。
func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

// ValidID 校验容器、镜像、网络、卷等标识，拒绝空白和 shell 元字符。
func ValidID(value string) bool {
	return idPattern.MatchString(strings.TrimSpace(value))
}

// ValidImage 校验镜像名，允许仓库路径和标签。
func ValidImage(value string) bool {
	text := strings.TrimSpace(value)
	if text == "" || strings.Contains(text, "..") {
		return false
	}
	return imagePattern.MatchString(text)
}

// ValidHostID 校验主机主键，避免把外部输入拼进路径或命令。
func ValidHostID(value string) bool {
	text := strings.TrimSpace(value)
	if text == "" || len(text) > 64 {
		return false
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// RunSSH 在已认证的 SSH 连接上执行命令，不打开交互终端。
func RunSSH(client *ssh.Client, command string, timeout time.Duration) (string, error) {
	return RunSSHInput(client, command, "", timeout)
}

// lockedBuffer 串行合并 SSH 标准输出和错误输出。crypto/ssh 会并发拷贝两路数据，裸 Buffer 会丢内容。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// RunSSHInput 在 SSH 上执行命令，可选把内容写入标准输入。
func RunSSHInput(client *ssh.Client, command, stdin string, timeout time.Duration) (string, error) {
	// 1. 校验连接和命令，拒绝空执行
	// 2. 新开通道跑命令，超时则关闭会话
	// 3. 用加锁缓冲合并标准输出和错误输出，避免并发拷贝丢数据
	if client == nil {
		return "", fmt.Errorf("SSH 会话不存在")
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return "", fmt.Errorf("命令不能为空")
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	sess, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("无法执行远端命令")
	}
	defer sess.Close()
	if stdin != "" {
		sess.Stdin = strings.NewReader(stdin)
	}
	var output lockedBuffer
	sess.Stdout = &output
	sess.Stderr = &output
	done := make(chan error, 1)
	go func() {
		done <- sess.Run(command)
	}()
	select {
	case runErr := <-done:
		return output.String(), runErr
	case <-time.After(timeout):
		_ = sess.Close()
		<-done
		return output.String(), fmt.Errorf("远端命令超时")
	}
}

// RunLocal 在本机 shell 执行命令。
func RunLocal(command string, timeout time.Duration) (string, error) {
	// 1. 校验命令
	// 2. 按系统选择 shell
	// 3. 超时取消并返回合并输出
	command = strings.TrimSpace(command)
	if command == "" {
		return "", fmt.Errorf("命令不能为空")
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		shell := strings.TrimSpace(os.Getenv("SHELL"))
		if shell == "" {
			shell = "/bin/sh"
		}
		cmd = exec.CommandContext(ctx, shell, "-lc", command)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return buf.String(), fmt.Errorf("本地命令超时")
	}
	return buf.String(), err
}

// ClassifySudoError 把 sudo 失败收敛成前端可识别的业务错误。
func ClassifySudoError(output string, runErr error, nopass bool) error {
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
		return fmt.Errorf("无法提升权限")
	}
	return nil
}

// SudoCommand 拼出 sudo 命令。密码只通过标准输入传递，不进命令行。
func SudoCommand(inner string, password string) string {
	inner = strings.TrimSpace(inner)
	if password == "" {
		return "sudo -n -- " + inner
	}
	return "sudo -S -p '' -- " + inner
}
