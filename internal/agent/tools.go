package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"uterm/internal/ids"
	"uterm/internal/session"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"golang.org/x/crypto/ssh"
)

const (
	commandTimeout   = 60 * time.Second
	confirmTimeout   = 5 * time.Minute
	maxCommandLen    = 8000
	maxCommandOutput = 64 * 1024
)

type contextTool struct {
	svc       *Service
	sessionID string
}

type commandTool struct {
	svc          *Service
	chatID       string
	sessionID    string
	mode         string
	allowCommand bool
}

type commandArgs struct {
	Command string `json:"command"`
}

func newBuiltinTools(svc *Service, chatID, sessionID, mode string, allowCommand bool) []tool.BaseTool {
	return []tool.BaseTool{
		&contextTool{svc: svc, sessionID: sessionID},
		&commandTool{svc: svc, chatID: chatID, sessionID: sessionID, mode: normalizeMode(mode), allowCommand: allowCommand},
	}
}

func (t *contextTool) Info(context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "get_terminal_context",
		Desc: "Get the current terminal session type, title, host id, connection state and recent on-screen output.",
	}, nil
}

func (t *contextTool) InvokableRun(context.Context, string, ...tool.Option) (string, error) {
	if t.svc == nil || t.svc.manager == nil || t.sessionID == "" {
		return `{"connected":false,"reason":"no active terminal"}`, nil
	}
	info, ok := t.svc.manager.Lookup(t.sessionID)
	if !ok {
		return `{"connected":false,"reason":"session not found"}`, nil
	}
	raw, err := json.Marshal(map[string]any{
		"session_id":    info.ID,
		"kind":          info.Kind,
		"host_id":       info.HostID,
		"title":         info.Title,
		"connected":     info.Connected,
		"has_ssh":       info.HasSSH,
		"recent_output": recentTerminalOutput(t.svc.manager.Scrollback(t.sessionID)),
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (t *commandTool) Info(context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "run_terminal_command",
		Desc: "Run a shell command in the current terminal after the user confirms. Use this for inspecting or changing the remote/local system.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"command": {
				Type:     schema.String,
				Desc:     "The exact shell command to run",
				Required: true,
			},
		}),
	}, nil
}

func (t *commandTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	// 1. 解析命令并校验当前会话仍可用
	// 2. 串行发出确认事件，等待用户同意或拒绝
	// 3. 同意后在 SSH 或本地独立执行，截断输出后返回
	var args commandArgs
	if strings.TrimSpace(argumentsInJSON) != "" {
		if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
			return "", fmt.Errorf("命令参数无效")
		}
	}
	command := strings.TrimSpace(args.Command)
	if command == "" {
		return "", fmt.Errorf("命令不能为空")
	}
	if utf8.RuneCountInString(command) > maxCommandLen {
		return "", fmt.Errorf("命令过长")
	}
	if !t.allowCommand || !modeAllowsCommand(t.mode) {
		return "当前不会执行命令。请让用户切换到可执行的风险模式后再试。", nil
	}
	if t.svc == nil || t.svc.manager == nil || t.sessionID == "" {
		return "当前没有可用终端，无法执行命令。", nil
	}
	info, ok := t.svc.manager.Lookup(t.sessionID)
	if !ok || !info.Connected {
		return "当前终端不可用，无法执行命令。", nil
	}

	// 并行工具调用时一次只确认并执行一条命令，避免后一次确认盖掉前一次
	t.svc.commandMu.Lock()
	defer t.svc.commandMu.Unlock()

	callID := compose.GetToolCallID(ctx)
	// 先推工具调用，界面才能显示即将执行的命令
	t.svc.emit(Event{
		ChatID:     t.chatID,
		Type:       "tool_call",
		ToolName:   "run_terminal_command",
		ToolCallID: callID,
		Arguments:  argumentsInJSON,
		Command:    command,
	})
	if commandNeedsConfirm(t.mode, command, t.svc.commandPolicy()) {
		promptID := ids.New()
		wait := t.svc.registerConfirm(t.chatID, promptID)
		t.svc.emit(Event{
			ChatID:     t.chatID,
			Type:       "confirm",
			PromptID:   promptID,
			Command:    command,
			ToolName:   "run_terminal_command",
			ToolCallID: callID,
		})
		timer := time.NewTimer(confirmTimeout)
		defer timer.Stop()
		var accepted bool
		select {
		case accepted = <-wait:
		case <-ctx.Done():
			t.svc.dropConfirm(promptID)
			return "命令已取消。", nil
		case <-timer.C:
			t.svc.dropConfirm(promptID)
			return "等待确认超时，命令未执行。", nil
		}
		if !accepted {
			return "用户拒绝执行该命令。", nil
		}
	}
	output, err := runSessionCommand(ctx, t.svc.manager, info, command)
	if err != nil {
		return truncateOutput(fmt.Sprintf("命令执行失败: %s\n%s", err.Error(), output)), nil
	}
	if strings.TrimSpace(output) == "" {
		return "命令已执行，没有输出。", nil
	}
	return truncateOutput(output), nil
}

func runSessionCommand(ctx context.Context, manager *session.Manager, info session.Info, command string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	if info.Kind == "ssh" {
		client, err := manager.Client(info.ID)
		if err != nil {
			return "", err
		}
		return runSSHCommand(runCtx, client, command)
	}
	return runLocalCommand(runCtx, command)
}

func runSSHCommand(ctx context.Context, client *ssh.Client, command string) (string, error) {
	if client == nil {
		return "", fmt.Errorf("SSH 会话不存在")
	}
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	done := make(chan struct {
		out []byte
		err error
	}, 1)
	go func() {
		out, runErr := sess.CombinedOutput(command)
		done <- struct {
			out []byte
			err error
		}{out: out, err: runErr}
	}()
	select {
	case <-ctx.Done():
		_ = sess.Close()
		return "", fmt.Errorf("命令超时或已取消")
	case result := <-done:
		return string(result.out), result.err
	}
}

func runLocalCommand(ctx context.Context, command string) (string, error) {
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
	return buf.String(), err
}

/** 去掉终端控制符，截取最近一段屏幕输出给助手。 */
func recentTerminalOutput(raw []byte) string {
	// 1. 空缓冲直接返回空串
	// 2. 去掉 ANSI 和回车，只保留可读文本
	// 3. 只取末尾一段，避免把整段滚动历史塞进上下文
	if len(raw) == 0 {
		return ""
	}
	text := stripANSI(string(raw))
	text = strings.ToValidUTF8(text, "")
	text = strings.TrimSpace(text)
	const limit = 12 * 1024
	if len(text) > limit {
		text = text[len(text)-limit:]
	}
	return text
}

func stripANSI(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == 0x1b && i+1 < len(text) {
			next := text[i+1]
			if next == '[' {
				i += 2
				for i < len(text) {
					c := text[i]
					if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
						break
					}
					i++
				}
				continue
			}
			if next == ']' {
				i += 2
				for i < len(text) && text[i] != 0x07 {
					if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
						i++
						break
					}
					i++
				}
				continue
			}
			i++
			continue
		}
		if ch == '\r' {
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func truncateOutput(text string) string {
	if len(text) <= maxCommandOutput {
		return text
	}
	return text[:maxCommandOutput] + "\n...[output truncated]"
}
