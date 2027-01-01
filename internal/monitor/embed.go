package monitor

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"uterm/internal/paths"
	"uterm/internal/version"
)

//go:embed agents/uterm-agent-linux-amd64 agents/uterm-agent-linux-arm64
var agentFS embed.FS

const localHostID = "local"

// AgentVersion 与客户端版本、collector.Version 保持一致，用于判断是否需要升级。
const AgentVersion = version.Current

// localAgentPath 把嵌入的本机架构 Agent 释放到数据目录。
func localAgentPath() (string, error) {
	if err := extractLocalAgent(false); err != nil {
		return "", err
	}
	dataDir, err := paths.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "agents", "uterm-agent"), nil
}

// extractLocalAgent 释放本机 Agent。force 为 true 时覆盖已有文件。
func extractLocalAgent(force bool) error {
	// 1. 仅 Linux 本机需要独立 Agent 进程
	// 2. 按当前架构选出嵌入文件
	// 3. 写入数据目录并赋予仅当前用户可执行权限
	if runtime.GOOS != "linux" {
		return fmt.Errorf("本机采集 Agent 仅支持 Linux")
	}
	name, err := agentFileName(runtime.GOARCH)
	if err != nil {
		return err
	}
	raw, err := agentFS.ReadFile("agents/" + name)
	if err != nil || len(raw) == 0 {
		return fmt.Errorf("本地未打包采集 Agent")
	}
	dataDir, err := paths.DataDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(dataDir, "agents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	target := filepath.Join(dir, "uterm-agent")
	if !force {
		if info, statErr := os.Stat(target); statErr == nil && info.Size() == int64(len(raw)) {
			return nil
		}
	}
	return os.WriteFile(target, raw, 0o700)
}

// bundledAgent 按远端架构取出要上传的二进制。
func bundledAgent(arch string) ([]byte, error) {
	name, err := agentFileName(arch)
	if err != nil {
		return nil, err
	}
	raw, err := agentFS.ReadFile("agents/" + name)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("本地未打包采集 Agent")
	}
	return raw, nil
}

func agentFileName(arch string) (string, error) {
	switch strings.TrimSpace(arch) {
	case "amd64", "x86_64":
		return "uterm-agent-linux-amd64", nil
	case "arm64", "aarch64":
		return "uterm-agent-linux-arm64", nil
	default:
		return "", fmt.Errorf("不支持的系统架构")
	}
}
