package monitor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"uterm/internal/collector"
	"uterm/internal/remote"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// AgentStatus 某台主机上的采集 Agent 状态。
type AgentStatus struct {
	HostID           string `json:"host_id"`
	Installed        bool   `json:"installed"`
	Running          bool   `json:"running"`
	Version          string `json:"version"`
	NeedUpgrade      bool   `json:"need_upgrade"`
	Status           string `json:"status"`
	LastError        string `json:"last_error"`
	LastSeq          int64  `json:"last_seq"`
	WantRunning      bool   `json:"want_running"`
	TelemetryEnabled bool   `json:"telemetry_enabled"`
}

func (s *Service) localAgentCmd(args ...string) (string, error) {
	bin, err := localAgentPath()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err = cmd.Run()
	return buf.String(), err
}

func validRemoteHome(raw string) (string, bool) {
	home := strings.TrimSpace(raw)
	if home == "" || !strings.HasPrefix(home, "/") || strings.Contains(home, "..") {
		return "", false
	}
	return home, true
}

func (s *Service) remoteHome(client *ssh.Client) (string, error) {
	if client == nil {
		return "", fmt.Errorf("SSH 会话不存在")
	}
	// SFTP Getwd is a working directory and some servers return "." or "/".
	// Read the account home from the authenticated shell first.
	if out, err := runRemote(client, "printf '%s' \"$HOME\"", 10*time.Second); err == nil {
		if home, ok := validRemoteHome(out); ok {
			return home, nil
		}
	}
	if ftp, err := sftp.NewClient(client); err == nil {
		wd, wdErr := ftp.Getwd()
		_ = ftp.Close()
		if wdErr == nil {
			if home, ok := validRemoteHome(wd); ok {
				return home, nil
			}
		}
	}
	return "", fmt.Errorf("无法读取远端用户目录")
}

func remoteAgentBin(home string) string {
	return path.Join(home, ".uterm", "bin", "uterm-agent")
}

func (s *Service) remoteAgentCmd(client *ssh.Client, home string, timeout time.Duration, args ...string) (string, error) {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, remote.ShellQuote(remoteAgentBin(home)))
	for _, arg := range args {
		parts = append(parts, remote.ShellQuote(arg))
	}
	return runRemote(client, strings.Join(parts, " "), timeout)
}

// QueryAgent 查询安装和运行状态。未认证 SSH 会直接失败。
func (s *Service) QueryAgent(hostID string) (AgentStatus, error) {
	// 1. 本机读本地 Agent
	// 2. 远端必须先建立已认证 SSH，家目录失败时重拨一次
	// 3. 对照内置版本判断是否可升级
	hostID = normalizeHost(hostID)
	cursor, _ := s.store.GetMonitorCursor(hostID)
	status := AgentStatus{HostID: hostID, WantRunning: cursor.WantRunning, TelemetryEnabled: true, LastError: cursor.LastError}
	if cfg, cfgErr := s.GetConfig(hostID); cfgErr == nil {
		status.TelemetryEnabled = cfg.TelemetryEnabled
	}
	if isLocal(hostID) {
		return s.queryLocalAgent(status)
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		status.Status = "error"
		status.LastError = err.Error()
		return status, err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		// 家目录探测失败时丢掉自建连接并重拨一次，避免偶发空输出把面板钉在错误态
		s.pool.Drop(hostID)
		client, err = s.pool.Client(hostID)
		if err != nil {
			status.Status = "error"
			status.LastError = err.Error()
			return status, err
		}
		home, err = s.remoteHome(client)
		if err != nil {
			s.pool.Drop(hostID)
			return status, err
		}
	}
	quoted := remote.ShellQuote(remoteAgentBin(home))
	out, runErr := runRemote(client, "test -x "+quoted+" && "+quoted+" status", 15*time.Second)
	if runErr != nil {
		// 升级替换文件时可能短暂无法执行，存在二进制则不要误判成未安装
		exists, existsErr := runRemote(client, "test -x "+quoted+" && printf yes", 10*time.Second)
		if existsErr == nil && strings.TrimSpace(exists) == "yes" {
			status.Installed = true
			status.Status = "error"
			status.LastError = "暂时无法读取 Agent 状态"
			return status, nil
		}
		status.Status = "missing"
		return status, nil
	}
	var remoteStatus collector.Status
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &remoteStatus) != nil {
		status.Status = "error"
		status.LastError = "无法解析 Agent 状态"
		return status, nil
	}
	status.Installed = true
	status.Running = remoteStatus.Running
	status.Version = remoteStatus.Version
	status.LastSeq = remoteStatus.LastSeq
	if remoteStatus.LastError != "" {
		status.LastError = remoteStatus.LastError
	}
	status.NeedUpgrade = remoteStatus.Version != "" && remoteStatus.Version != AgentVersion
	status.Status = agentStatusText(status)
	return status, nil
}

func (s *Service) queryLocalAgent(status AgentStatus) (AgentStatus, error) {
	if _, err := localAgentPath(); err != nil {
		status.Status = "missing"
		status.LastError = err.Error()
		return status, nil
	}
	out, err := s.localAgentCmd("status")
	if err != nil {
		status.Installed = true
		status.Status = "stopped"
		return status, nil
	}
	var local collector.Status
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &local) != nil {
		status.Installed = true
		status.Status = "error"
		return status, nil
	}
	status.Installed = true
	status.Running = local.Running
	status.Version = local.Version
	status.LastSeq = local.LastSeq
	if local.LastError != "" {
		status.LastError = local.LastError
	}
	status.NeedUpgrade = local.Version != "" && local.Version != AgentVersion
	status.Status = agentStatusText(status)
	return status, nil
}

func agentStatusText(status AgentStatus) string {
	if !status.Installed {
		return "missing"
	}
	if status.NeedUpgrade {
		return "upgrade"
	}
	if status.Running {
		return "running"
	}
	return "stopped"
}

// InstallAgent 把本地打包的 Agent 安装到远端并按当前期望决定是否启动。
func (s *Service) InstallAgent(hostID string) (AgentStatus, error) {
	// 1. 本机只需释放内置二进制
	// 2. 远端经已认证 SSH 探测架构并上传
	// 3. 用户目录安装，默认不走 sudo
	hostID = normalizeHost(hostID)
	if isLocal(hostID) {
		if err := extractLocalAgent(true); err != nil {
			return AgentStatus{}, err
		}
		if cfg, cfgErr := s.GetConfig(hostID); cfgErr == nil {
			_ = collector.SaveOptions(cfg)
		}
		return s.QueryAgent(hostID)
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return AgentStatus{}, err
	}
	if err := s.installRemote(client, hostID); err != nil {
		return AgentStatus{}, err
	}
	if cfg, cfgErr := s.GetConfig(hostID); cfgErr == nil {
		_ = s.applyConfig(hostID, cfg)
	}
	cursor, _ := s.store.GetMonitorCursor(hostID)
	if cursor.WantRunning {
		interval := s.intervalSec()
		if cfg, cfgErr := s.GetConfig(hostID); cfgErr == nil && cfg.IntervalSec >= 2 {
			interval = cfg.IntervalSec
		}
		_, _ = s.startRemoteAgent(client, hostID, interval)
	}
	return s.QueryAgent(hostID)
}

func (s *Service) remoteArch(client *ssh.Client) (string, error) {
	// 部分受限 SSH 账号 PATH 不完整，依次尝试绝对路径和 HOSTTYPE
	archOut, err := runRemote(client, "(/bin/uname -m 2>/dev/null || uname -m 2>/dev/null || printf '%s' \"$HOSTTYPE\")", 10*time.Second)
	arch := strings.TrimSpace(strings.Split(archOut, "\n")[0])
	if err != nil && arch == "" {
		return "", fmt.Errorf("无法探测远端架构: %v", err)
	}
	if _, nameErr := agentFileName(arch); nameErr != nil {
		return "", fmt.Errorf("无法识别远端架构 %q: %w", arch, nameErr)
	}
	return arch, nil
}

func (s *Service) installRemote(client *ssh.Client, hostID string) error {
	arch, err := s.remoteArch(client)
	if err != nil {
		return err
	}
	raw, err := bundledAgent(arch)
	if err != nil {
		return fmt.Errorf("无法识别远端架构 %q: %w", arch, err)
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return err
	}
	if _, err := runRemote(client, `mkdir -p "$HOME/.uterm/bin" "$HOME/.uterm/agent" && chmod 700 "$HOME/.uterm" "$HOME/.uterm/bin" "$HOME/.uterm/agent"`, 15*time.Second); err != nil {
		return fmt.Errorf("无法创建远端安装目录: %v", err)
	}
	ftp, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("无法打开 SFTP: %v", err)
	}
	defer ftp.Close()
	target := remoteAgentBin(home)
	tmp := target + ".tmp"
	file, err := ftp.Create(tmp)
	if err != nil {
		return fmt.Errorf("无法上传采集 Agent: %v", err)
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		_ = ftp.Remove(tmp)
		return fmt.Errorf("无法上传采集 Agent")
	}
	_ = file.Close()
	if err := ftp.Chmod(tmp, 0o755); err != nil {
		_ = ftp.Remove(tmp)
		return fmt.Errorf("无法设置 Agent 权限")
	}
	_ = ftp.Remove(target)
	if err := ftp.Rename(tmp, target); err != nil {
		_ = ftp.Remove(tmp)
		return fmt.Errorf("无法安装采集 Agent")
	}
	_ = hostID
	return nil
}

// StartAgent 发出启动命令。关闭客户端不会走到这里。
func (s *Service) StartAgent(hostID string, interval int) error {
	hostID = normalizeHost(hostID)
	if interval < 2 {
		interval = s.intervalSec()
	}
	s.setWantRunning(hostID, true, "")
	if isLocal(hostID) {
		if _, err := localAgentPath(); err != nil {
			return err
		}
		_, err := s.localAgentCmd("start", "--interval", fmt.Sprintf("%d", interval))
		return err
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return err
	}
	_, err = s.startRemoteAgent(client, hostID, interval)
	return err
}

func (s *Service) startRemoteAgent(client *ssh.Client, hostID string, interval int) (string, error) {
	home, err := s.remoteHome(client)
	if err != nil {
		return "", err
	}
	out, err := s.remoteAgentCmd(client, home, 20*time.Second, "start", "--interval", fmt.Sprintf("%d", interval))
	if err != nil {
		return out, fmt.Errorf("无法启动采集 Agent")
	}
	_ = hostID
	return out, nil
}

// StopAgent 只有客户端明确停止时才停采集。
func (s *Service) StopAgent(hostID string) error {
	hostID = normalizeHost(hostID)
	s.setWantRunning(hostID, false, "")
	if isLocal(hostID) {
		_, err := s.localAgentCmd("stop")
		return err
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return err
	}
	_, err = s.remoteAgentCmd(client, home, 15*time.Second, "stop")
	return err
}

// SetTelemetry toggles collection while keeping the Agent process alive.
func (s *Service) SetTelemetry(hostID string, enabled bool) error {
	hostID = normalizeHost(hostID)
	cfg, err := s.GetConfig(hostID)
	if err != nil {
		cfg = collector.DefaultOptions()
	}
	cfg.TelemetryEnabled = enabled
	cfg = cfg.Normalize()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = s.store.SetSetting(configKey(hostID), string(raw)); err != nil {
		return err
	}
	return s.applyConfig(hostID, cfg)
}

// UpgradeAgent 先停进程，替换二进制，再按升级前状态决定是否拉起。
func (s *Service) UpgradeAgent(hostID string) (AgentStatus, error) {
	// 1. 记录升级前是否在运行
	// 2. 停止后替换文件，失败则回滚旧文件
	// 3. 原先在跑则重新启动
	hostID = normalizeHost(hostID)
	before, err := s.QueryAgent(hostID)
	if err != nil {
		return AgentStatus{}, err
	}
	if isLocal(hostID) {
		_, _ = s.localAgentCmd("stop")
		if err := extractLocalAgent(true); err != nil {
			return AgentStatus{}, err
		}
		if before.Running || before.WantRunning {
			_, _ = s.localAgentCmd("start", "--interval", fmt.Sprintf("%d", s.intervalSec()))
		}
		return s.QueryAgent(hostID)
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return AgentStatus{}, err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return AgentStatus{}, err
	}
	_, _ = s.remoteAgentCmd(client, home, 15*time.Second, "stop")
	backup := remoteAgentBin(home) + ".bak"
	_, _ = runRemote(client, "cp "+remote.ShellQuote(remoteAgentBin(home))+" "+remote.ShellQuote(backup), 10*time.Second)
	if err := s.installRemote(client, hostID); err != nil {
		_, _ = runRemote(client, "mv "+remote.ShellQuote(backup)+" "+remote.ShellQuote(remoteAgentBin(home)), 10*time.Second)
		if before.Running {
			_, _ = s.startRemoteAgent(client, hostID, s.intervalSec())
		}
		return AgentStatus{}, err
	}
	_, _ = runRemote(client, "rm -f "+remote.ShellQuote(backup), 10*time.Second)
	if before.Running || before.WantRunning {
		_, _ = s.startRemoteAgent(client, hostID, s.intervalSec())
	}
	return s.QueryAgent(hostID)
}

// UninstallAgent 停止并删除远端二进制，可选保留历史样本。
func (s *Service) UninstallAgent(hostID string, keepData bool) error {
	hostID = normalizeHost(hostID)
	s.setWantRunning(hostID, false, "")
	if isLocal(hostID) {
		_, _ = s.localAgentCmd("stop")
		if !keepData {
			_, _ = s.localAgentCmd("purge")
		}
		bin, err := localAgentPath()
		if err == nil {
			_ = os.Remove(bin)
		}
		return nil
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return err
	}
	_, _ = s.remoteAgentCmd(client, home, 15*time.Second, "stop")
	if !keepData {
		_, _ = s.remoteAgentCmd(client, home, 15*time.Second, "purge")
	}
	_, err = runRemote(client, "rm -f "+remote.ShellQuote(remoteAgentBin(home)), 10*time.Second)
	if err != nil {
		return fmt.Errorf("无法卸载采集 Agent")
	}
	cursor, _ := s.store.GetMonitorCursor(hostID)
	cursor.HostID = hostID
	cursor.LastSeq = 0
	cursor.Status = "missing"
	_ = s.store.SaveMonitorCursor(cursor)
	return nil
}

func (s *Service) setWantRunning(hostID string, want bool, lastErr string) {
	cursor, _ := s.store.GetMonitorCursor(hostID)
	cursor.HostID = hostID
	cursor.WantRunning = want
	if lastErr != "" {
		cursor.LastError = lastErr
	}
	_ = s.store.SaveMonitorCursor(cursor)
}

func normalizeHost(hostID string) string {
	if isLocal(hostID) {
		return localHostID
	}
	return strings.TrimSpace(hostID)
}
