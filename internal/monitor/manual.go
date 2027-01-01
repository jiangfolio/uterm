package monitor

import (
	"fmt"
	"os"
	"strings"

	"uterm/internal/remote"
)

// ManualInstallGuide 手动安装向导所需的架构、路径和命令。
type ManualInstallGuide struct {
	HostID     string `json:"host_id"`
	Arch       string `json:"arch"`
	FileName   string `json:"file_name"`
	RemotePath string `json:"remote_path"`
	Commands   string `json:"commands"`
}

// ManualInstallGuide 探测远端架构并给出手动安装命令。Agent 仍由客户端经 SSH 调用，不监听端口。
func (s *Service) ManualInstallGuide(hostID string) (ManualInstallGuide, error) {
	// 1. 仅远端主机需要手动安装
	// 2. 经已认证 SSH 探测架构
	// 3. 组装用户目录下的安装和启动命令
	hostID = normalizeHost(hostID)
	if isLocal(hostID) {
		return ManualInstallGuide{}, fmt.Errorf("本机无需手动安装 Agent")
	}
	if !remote.ValidHostID(hostID) {
		return ManualInstallGuide{}, fmt.Errorf("主机无效")
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return ManualInstallGuide{}, err
	}
	arch, err := s.remoteArch(client)
	if err != nil {
		return ManualInstallGuide{}, err
	}
	fileName, err := agentFileName(arch)
	if err != nil {
		return ManualInstallGuide{}, err
	}
	return ManualInstallGuide{
		HostID:     hostID,
		Arch:       arch,
		FileName:   fileName,
		RemotePath: "$HOME/.uterm/bin/uterm-agent",
		Commands:   manualInstallCommands(),
	}, nil
}

// ExportAgent 按远端架构导出内置 Agent 文件，供用户手动拷贝到服务器。
func (s *Service) ExportAgent(hostID string) (string, error) {
	// 1. 探测架构并取出对应内置二进制
	// 2. 弹出保存对话框
	// 3. 写出可执行文件
	guide, err := s.ManualInstallGuide(hostID)
	if err != nil {
		return "", err
	}
	raw, err := bundledAgent(guide.Arch)
	if err != nil {
		return "", err
	}
	if s.app == nil {
		return "", fmt.Errorf("无法打开保存对话框")
	}
	path, err := s.app.Dialog.SaveFile().
		SetFilename("uterm-agent").
		AddFilter("Agent", "*").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, raw, 0o755); err != nil {
		return "", fmt.Errorf("无法写出 Agent 文件")
	}
	return path, nil
}

// VerifyManualInstall 检查用户是否已把 Agent 放到约定路径，并同步监控配置。
func (s *Service) VerifyManualInstall(hostID string) (AgentStatus, error) {
	// 1. 经 SSH 查询安装状态
	// 2. 已安装则写入当前监控配置
	hostID = normalizeHost(hostID)
	if isLocal(hostID) {
		return AgentStatus{}, fmt.Errorf("本机无需手动安装 Agent")
	}
	if !remote.ValidHostID(hostID) {
		return AgentStatus{}, fmt.Errorf("主机无效")
	}
	status, err := s.QueryAgent(hostID)
	if err != nil {
		return status, err
	}
	if !status.Installed {
		return status, fmt.Errorf("尚未检测到 Agent，请确认文件已放到 ~/.uterm/bin/uterm-agent")
	}
	if cfg, cfgErr := s.GetConfig(hostID); cfgErr == nil {
		_ = s.applyConfig(hostID, cfg)
	}
	return s.QueryAgent(hostID)
}

func manualInstallCommands() string {
	return strings.Join([]string{
		`mkdir -p "$HOME/.uterm/bin" "$HOME/.uterm/agent"`,
		`chmod 700 "$HOME/.uterm" "$HOME/.uterm/bin" "$HOME/.uterm/agent"`,
		`install -m 755 ./uterm-agent "$HOME/.uterm/bin/uterm-agent"`,
		`"$HOME/.uterm/bin/uterm-agent" start --interval 5`,
		`"$HOME/.uterm/bin/uterm-agent" status`,
	}, "\n")
}
