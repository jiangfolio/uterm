package collector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Options 控制采集范围、进程/容器筛选和 Agent 运行参数。
type Options struct {
	TelemetryEnabled bool     `json:"telemetry_enabled"`
	IntervalSec      int      `json:"interval_sec"`
	RetainHours      int      `json:"retain_hours"`
	CollectDocker    bool     `json:"collect_docker"`
	CollectProcess   bool     `json:"collect_process"`
	ProcessTop       int      `json:"process_top"`
	ProcessNames     []string `json:"process_names"`
	ContainerNames   []string `json:"container_names"`
}

// DefaultOptions 返回默认采集参数：采集 Docker 和前列进程。
func DefaultOptions() Options {
	return Options{
		TelemetryEnabled: true,
		IntervalSec:      5,
		RetainHours:      24,
		CollectDocker:    true,
		CollectProcess:   true,
		ProcessTop:       8,
		ProcessNames:     []string{},
		ContainerNames:   []string{},
	}
}

// Normalize 把采集参数收敛到安全范围。
func (o Options) Normalize() Options {
	// 1. 间隔和保留期限制在可用区间
	// 2. 进程条数给默认上限
	// 3. 名称列表去空并去重
	out := o
	if out.IntervalSec < 2 {
		out.IntervalSec = 5
	}
	if out.IntervalSec > 60 {
		out.IntervalSec = 60
	}
	if out.RetainHours < 1 {
		out.RetainHours = 24
	}
	if out.RetainHours > 168 {
		out.RetainHours = 168
	}
	if out.ProcessTop <= 0 {
		out.ProcessTop = 8
	}
	if out.ProcessTop > 30 {
		out.ProcessTop = 30
	}
	out.ProcessNames = uniqueNames(out.ProcessNames)
	out.ContainerNames = uniqueNames(out.ContainerNames)
	return out
}

// ConfigPath 返回 Agent 采集配置路径。
func ConfigPath() (string, error) {
	dir, err := AgentDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// ParseOptions 用已有字段覆盖默认值，避免缺省布尔被当成关闭。
func ParseOptions(raw []byte) Options {
	// 1. 空内容直接用默认采集参数
	// 2. 只覆盖 JSON 里实际出现的字段
	// 3. 再收敛到安全范围
	opt := DefaultOptions()
	if len(raw) == 0 {
		return opt
	}
	var overlay Options
	if json.Unmarshal(raw, &overlay) != nil {
		return DefaultOptions()
	}
	var present map[string]json.RawMessage
	if json.Unmarshal(raw, &present) != nil {
		return DefaultOptions()
	}
	if _, ok := present["interval_sec"]; ok {
		opt.IntervalSec = overlay.IntervalSec
	}
	if _, ok := present["telemetry_enabled"]; ok {
		opt.TelemetryEnabled = overlay.TelemetryEnabled
	}
	if _, ok := present["retain_hours"]; ok {
		opt.RetainHours = overlay.RetainHours
	}
	if _, ok := present["collect_docker"]; ok {
		opt.CollectDocker = overlay.CollectDocker
	}
	if _, ok := present["collect_process"]; ok {
		opt.CollectProcess = overlay.CollectProcess
	}
	if _, ok := present["process_top"]; ok {
		opt.ProcessTop = overlay.ProcessTop
	}
	if _, ok := present["process_names"]; ok {
		opt.ProcessNames = overlay.ProcessNames
	}
	if _, ok := present["container_names"]; ok {
		opt.ContainerNames = overlay.ContainerNames
	}
	return opt.Normalize()
}

// LoadOptions 读取本地配置，缺失或损坏时回落到默认值。
func LoadOptions() Options {
	path, err := ConfigPath()
	if err != nil {
		return DefaultOptions()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return DefaultOptions()
	}
	return ParseOptions(raw)
}

// SaveOptions 把采集配置写入用户目录，供运行中的 Agent 下一轮读取。
func SaveOptions(opt Options) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(opt.Normalize(), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func uniqueNames(list []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(list))
	for _, item := range list {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

func nameAllowed(name string, allow []string) bool {
	if len(allow) == 0 {
		return true
	}
	name = strings.TrimPrefix(strings.TrimSpace(name), "/")
	if name == "" {
		return false
	}
	for _, item := range allow {
		item = strings.TrimPrefix(strings.TrimSpace(item), "/")
		if item != "" && strings.EqualFold(item, name) {
			return true
		}
	}
	return false
}
