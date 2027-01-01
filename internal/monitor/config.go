package monitor

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"uterm/internal/collector"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const monitorConfigPrefix = "uterm.monitor.config."

// CollectTarget 可供选择的进程或容器。
type CollectTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CollectTargets 某台主机当前可勾选的采集对象。
type CollectTargets struct {
	Processes  []CollectTarget `json:"processes"`
	Containers []CollectTarget `json:"containers"`
}

func configKey(hostID string) string {
	return monitorConfigPrefix + normalizeHost(hostID)
}

// GetConfig 读取某台主机的监控配置。
func (s *Service) GetConfig(hostID string) (collector.Options, error) {
	hostID = normalizeHost(hostID)
	raw, err := s.store.GetSetting(configKey(hostID))
	if err != nil {
		return collector.DefaultOptions(), err
	}
	if strings.TrimSpace(raw) == "" {
		return collector.DefaultOptions(), nil
	}
	return collector.ParseOptions([]byte(raw)), nil
}

// SaveConfig 保存主机监控配置，并同步到本机或远端 Agent。
func (s *Service) SaveConfig(hostID string, opt collector.Options) (collector.Options, error) {
	// 1. 规范化参数并写入本地配置
	// 2. 本机直接落盘 Agent 配置
	// 3. 远端经已认证 SSH 写入用户目录，运行中的 Agent 下一轮生效
	hostID = normalizeHost(hostID)
	// Config forms created before the telemetry field existed decode it as false.
	// Preserve an existing enabled state for ordinary config edits.
	if current, err := s.GetConfig(hostID); err == nil && current.TelemetryEnabled && !opt.TelemetryEnabled {
		opt.TelemetryEnabled = true
	}
	opt = opt.Normalize()
	raw, err := json.Marshal(opt)
	if err != nil {
		return opt, err
	}
	if err := s.store.SetSetting(configKey(hostID), string(raw)); err != nil {
		return opt, err
	}
	if err := s.applyConfig(hostID, opt); err != nil {
		return opt, err
	}
	return opt, nil
}

// ListCollectTargets 返回当前可选择的进程和容器。
func (s *Service) ListCollectTargets(hostID string) (CollectTargets, error) {
	// 1. 优先列出未筛选的进程名和运行中容器
	// 2. 远端先走 Agent targets，旧版本再回落到最近样本
	// 3. 无命中时仍返回空列表，不把错误抛给勾选页
	hostID = normalizeHost(hostID)
	out := s.liveTargets(hostID)
	if len(out.Processes) > 0 || len(out.Containers) > 0 {
		return out, nil
	}
	return s.targetsFromSnapshot(hostID), nil
}

func (s *Service) liveTargets(hostID string) CollectTargets {
	out := CollectTargets{Processes: []CollectTarget{}, Containers: []CollectTarget{}}
	if isLocal(hostID) {
		return copyTargets(collector.ListTargets())
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return out
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return out
	}
	raw, err := s.remoteAgentCmd(client, home, 15*time.Second, "targets")
	if err == nil {
		var list collector.TargetList
		if json.Unmarshal([]byte(strings.TrimSpace(raw)), &list) == nil {
			copied := copyTargets(list)
			if len(copied.Processes) > 0 || len(copied.Containers) > 0 {
				return copied
			}
		}
	}
	return s.remoteFallbackTargets(client)
}

func (s *Service) remoteFallbackTargets(client *ssh.Client) CollectTargets {
	// 1. 旧 Agent 没有 targets 时，用固定只读命令列进程名
	// 2. 再尝试列出运行中容器名；失败则该侧留空
	out := CollectTargets{Processes: []CollectTarget{}, Containers: []CollectTarget{}}
	procOut, err := runRemote(client, "ps -eo comm=", 10*time.Second)
	if err == nil {
		seen := map[string]struct{}{}
		for _, line := range strings.Split(procOut, "\n") {
			name := strings.TrimSpace(line)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out.Processes = append(out.Processes, CollectTarget{ID: name, Name: name})
		}
	}
	dockerOut, dockerErr := runRemote(client, "docker ps --format '{{.Names}}'", 10*time.Second)
	if dockerErr == nil {
		for _, line := range strings.Split(dockerOut, "\n") {
			name := strings.TrimSpace(line)
			if name == "" {
				continue
			}
			out.Containers = append(out.Containers, CollectTarget{ID: name, Name: name})
		}
	}
	return out
}

func copyTargets(list collector.TargetList) CollectTargets {
	out := CollectTargets{Processes: []CollectTarget{}, Containers: []CollectTarget{}}
	for _, item := range list.Processes {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		out.Processes = append(out.Processes, CollectTarget{ID: name, Name: name})
	}
	for _, item := range list.Containers {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		out.Containers = append(out.Containers, CollectTarget{ID: name, Name: name})
	}
	return out
}

func (s *Service) targetsFromSnapshot(hostID string) CollectTargets {
	out := CollectTargets{Processes: []CollectTarget{}, Containers: []CollectTarget{}}
	latest, _ := s.store.LatestMonitorHost(hostID)
	var snap collector.Snapshot
	if latest.Payload != "" {
		_ = json.Unmarshal([]byte(latest.Payload), &snap)
	}
	if len(snap.Processes) == 0 && len(snap.Containers) == 0 {
		snap = s.liveSnapshot(hostID)
	}
	seenProc := map[string]struct{}{}
	for _, item := range snap.Processes {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		if _, ok := seenProc[strings.ToLower(name)]; ok {
			continue
		}
		seenProc[strings.ToLower(name)] = struct{}{}
		out.Processes = append(out.Processes, CollectTarget{ID: name, Name: name})
	}
	for _, item := range snap.Containers {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		out.Containers = append(out.Containers, CollectTarget{ID: name, Name: name})
	}
	return out
}

func (s *Service) applyConfig(hostID string, opt collector.Options) error {
	if isLocal(hostID) {
		return collector.SaveOptions(opt)
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return err
	}
	if _, err := runRemote(client, `mkdir -p "$HOME/.uterm/agent" && chmod 700 "$HOME/.uterm/agent"`, 10*time.Second); err != nil {
		return fmt.Errorf("无法写入采集配置")
	}
	ftp, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("无法打开 SFTP")
	}
	defer ftp.Close()
	raw, err := json.MarshalIndent(opt, "", "  ")
	if err != nil {
		return err
	}
	path := home + "/.uterm/agent/config.json"
	file, err := ftp.Create(path)
	if err != nil {
		return fmt.Errorf("无法写入采集配置")
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		return fmt.Errorf("无法写入采集配置")
	}
	_ = file.Close()
	_ = ftp.Chmod(path, 0o600)
	return nil
}

func (s *Service) liveSnapshot(hostID string) collector.Snapshot {
	if isLocal(hostID) {
		col := collector.New()
		defer col.Close()
		opt, _ := s.GetConfig(hostID)
		snap, err := col.SnapshotWith(opt)
		if err != nil {
			return collector.Snapshot{}
		}
		return snap
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return collector.Snapshot{}
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return collector.Snapshot{}
	}
	out, err := s.remoteAgentCmd(client, home, 15*time.Second, "snapshot")
	if err != nil {
		return collector.Snapshot{}
	}
	var snap collector.Snapshot
	_ = json.Unmarshal([]byte(strings.TrimSpace(out)), &snap)
	return snap
}
