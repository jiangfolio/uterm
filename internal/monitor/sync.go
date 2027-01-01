package monitor

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"uterm/internal/collector"
	"uterm/internal/store"
)

// HostView 面板展示用的最新数据。
type HostView struct {
	HostID     string                `json:"host_id"`
	Agent      AgentStatus           `json:"agent"`
	Snapshot   collector.Snapshot    `json:"snapshot"`
	History    []store.MonitorSample `json:"history"`
	Containers []store.MonitorSample `json:"containers"`
	Processes  []store.MonitorSample `json:"processes"`
	Error      string                `json:"error"`
}

// SyncHost 把一台主机的新样本拉回本地。失败只影响该主机。
func (s *Service) SyncHost(hostID string) error {
	// 1. 查询 Agent 状态，该跑却停了则自动拉起
	// 2. 远端序号回绕时清空本地游标，再按序号回补
	// 3. 写入本地样本并清理过期数据
	hostID = normalizeHost(hostID)
	status, err := s.QueryAgent(hostID)
	if err != nil {
		s.setWantRunningKeep(hostID, err.Error())
		return err
	}
	if !status.TelemetryEnabled {
		return nil
	}
	cursor, _ := s.store.GetMonitorCursor(hostID)
	if cursor.WantRunning && status.Installed && !status.Running {
		_ = s.StartAgent(hostID, s.intervalSec())
		status, _ = s.QueryAgent(hostID)
	}
	if status.Installed && shouldRewindCursor(cursor.LastSeq, status.LastSeq, status.Version) {
		// Agent 样本库被清空或重建后序号会回绕，必须从 0 重新拉取
		_ = s.store.ClearMonitorSamples(hostID)
		cursor.LastSeq = 0
		cursor.LastError = ""
		_ = s.store.SaveMonitorCursor(cursor)
	}
	if status.Installed {
		if err := s.pullInstalled(hostID, cursor.LastSeq); err != nil {
			s.setWantRunningKeep(hostID, err.Error())
			return err
		}
	} else {
		err := fmt.Errorf("Agent 未安装，无法采集遥测")
		s.setWantRunningKeep(hostID, err.Error())
		return err
	}
	_ = s.store.PruneMonitorSamples()
	cursor, _ = s.store.GetMonitorCursor(hostID)
	cursor.HostID = hostID
	cursor.Status = status.Status
	cursor.AgentVersion = status.Version
	cursor.LastError = status.LastError
	return s.store.SaveMonitorCursor(cursor)
}

func (s *Service) pullInstalled(hostID string, after int64) error {
	raw, err := s.pullJSON(hostID, after)
	if err != nil {
		return err
	}
	var samples []collector.Sample
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &samples); err != nil {
		return fmt.Errorf("无法解析远端样本")
	}
	rows := make([]store.MonitorSample, 0, len(samples)*4)
	last := after
	opt, _ := s.GetConfig(hostID)
	for _, sample := range samples {
		rows = append(rows, filterCollected(flattenSample(hostID, sample), opt)...)
		if sample.Seq > last {
			last = sample.Seq
		}
	}
	if err := s.store.InsertMonitorSamples(rows); err != nil {
		return err
	}
	cursor, _ := s.store.GetMonitorCursor(hostID)
	cursor.HostID = hostID
	cursor.LastSeq = last
	return s.store.SaveMonitorCursor(cursor)
}

func (s *Service) pullJSON(hostID string, after int64) (string, error) {
	arg := strconv.FormatInt(after, 10)
	if isLocal(hostID) {
		return s.localAgentCmd("pull", "--after", arg)
	}
	client, err := s.pool.Client(hostID)
	if err != nil {
		return "", err
	}
	home, err := s.remoteHome(client)
	if err != nil {
		return "", err
	}
	return s.remoteAgentCmd(client, home, 30*time.Second, "pull", "--after", arg)
}

func (s *Service) sampleFallback(hostID string) error {
	var snap collector.Snapshot
	var err error
	if isLocal(hostID) {
		col := collector.New()
		defer col.Close()
		opt, _ := s.GetConfig(hostID)
		snap, err = col.SnapshotWith(opt)
	} else {
		var clientErr error
		client, clientErr := s.pool.Client(hostID)
		if clientErr != nil {
			return clientErr
		}
		snap, err = snapshotProc(client)
	}
	if err != nil {
		return err
	}
	sample := collector.Sample{Seq: 0, CollectedAt: snap.CollectedAt, Payload: snap}
	opt, _ := s.GetConfig(hostID)
	return s.store.InsertMonitorSamples(filterCollected(flattenSample(hostID, sample), opt))
}

func flattenSample(hostID string, sample collector.Sample) []store.MonitorSample {
	// 1. 先写主机行，完整快照放进 payload
	// 2. 容器行带上负载、网络和磁盘 IO
	// 3. 进程行带上负载、磁盘和网络
	snap := sample.Payload
	diskPct := 0.0
	for _, disk := range snap.Disks {
		if disk.Mount == "/" {
			diskPct = disk.UsedPercent
			break
		}
		if disk.UsedPercent > diskPct {
			diskPct = disk.UsedPercent
		}
	}
	payload, _ := json.Marshal(snap)
	rows := []store.MonitorSample{{
		HostID:          hostID,
		Kind:            "host",
		Name:            "",
		RemoteSeq:       sample.Seq,
		CollectedAt:     sample.CollectedAt,
		CPUPercent:      snap.Host.CPUPercent,
		MemPercent:      snap.Host.MemPercent,
		MemUsed:         snap.Host.MemUsed,
		MemTotal:        snap.Host.MemTotal,
		Load1:           snap.Host.Load1,
		DiskUsedPercent: diskPct,
		DiskRead:        snap.Host.DiskRead,
		DiskWrite:       snap.Host.DiskWrite,
		NetRecv:         snap.Host.NetRecv,
		NetSent:         snap.Host.NetSent,
		Payload:         string(payload),
	}}
	for _, item := range snap.Containers {
		memPct := 0.0
		if item.MemLimit > 0 {
			memPct = float64(item.MemUsed) / float64(item.MemLimit) * 100
		}
		load := item.Load
		if load == 0 && item.CPUPercent > 0 {
			load = item.CPUPercent / 100
		}
		rows = append(rows, store.MonitorSample{
			HostID:      hostID,
			Kind:        "container",
			Name:        item.Name,
			RemoteSeq:   sample.Seq,
			CollectedAt: sample.CollectedAt,
			CPUPercent:  item.CPUPercent,
			MemPercent:  memPct,
			MemUsed:     item.MemUsed,
			MemTotal:    item.MemLimit,
			Load1:       load,
			NetRecv:     item.NetRx,
			NetSent:     item.NetTx,
			DiskRead:    item.BlockRead,
			DiskWrite:   item.BlockWrite,
		})
	}
	for _, item := range snap.Processes {
		name := item.Name
		if name == "" {
			name = strconv.Itoa(int(item.PID))
		} else {
			name = strconv.Itoa(int(item.PID)) + ":" + name
		}
		load := item.Load
		if load == 0 && item.CPUPercent > 0 {
			load = item.CPUPercent / 100
		}
		rows = append(rows, store.MonitorSample{
			HostID:      hostID,
			Kind:        "process",
			Name:        name,
			RemoteSeq:   sample.Seq,
			CollectedAt: sample.CollectedAt,
			CPUPercent:  item.CPUPercent,
			MemPercent:  item.MemPercent,
			MemUsed:     item.RSS,
			Load1:       load,
			DiskRead:    item.DiskRead,
			DiskWrite:   item.DiskWrite,
			NetRecv:     item.NetRecv,
			NetSent:     item.NetSent,
		})
	}
	return rows
}

func filterCollected(rows []store.MonitorSample, opt collector.Options) []store.MonitorSample {
	// 1. 主机样本始终保留
	// 2. 关闭 Docker/进程采集时丢掉对应行
	// 3. 已勾选名单时只保留名单内对象
	opt = opt.Normalize()
	out := make([]store.MonitorSample, 0, len(rows))
	for _, item := range rows {
		if item.Kind == "host" {
			out = append(out, item)
			continue
		}
		if item.Kind == "container" && (!opt.CollectDocker || !nameAllowedSample(item.Name, opt.ContainerNames)) {
			continue
		}
		if item.Kind == "process" && (!opt.CollectProcess || !nameAllowedSample(processSampleName(item.Name), opt.ProcessNames)) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func filterContainerMetrics(list []collector.ContainerMetrics, opt collector.Options) []collector.ContainerMetrics {
	opt = opt.Normalize()
	if !opt.CollectDocker {
		return []collector.ContainerMetrics{}
	}
	out := make([]collector.ContainerMetrics, 0, len(list))
	for _, item := range list {
		if nameAllowedSample(item.Name, opt.ContainerNames) {
			out = append(out, item)
		}
	}
	return out
}

func filterProcessMetrics(list []collector.ProcessMetrics, opt collector.Options) []collector.ProcessMetrics {
	opt = opt.Normalize()
	if !opt.CollectProcess {
		return []collector.ProcessMetrics{}
	}
	out := make([]collector.ProcessMetrics, 0, len(list))
	for _, item := range list {
		if nameAllowedSample(item.Name, opt.ProcessNames) {
			out = append(out, item)
		}
	}
	return out
}

func processSampleName(name string) string {
	text := strings.TrimSpace(name)
	if idx := strings.Index(text, ":"); idx > 0 {
		return text[idx+1:]
	}
	return text
}

func nameAllowedSample(name string, allow []string) bool {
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

func shouldRewindCursor(cursorSeq, remoteSeq int64, version string) bool {
	// 1. 没有解析到 Agent 版本，或远端还没有新序号时，不回绕
	// 2. 远端序号小于本地游标，说明样本库已重建
	if strings.TrimSpace(version) == "" {
		return false
	}
	return cursorSeq > 0 && remoteSeq > 0 && remoteSeq < cursorSeq
}

func (s *Service) setWantRunningKeep(hostID, lastErr string) {
	cursor, _ := s.store.GetMonitorCursor(hostID)
	cursor.HostID = hostID
	cursor.LastError = lastErr
	_ = s.store.SaveMonitorCursor(cursor)
}

// Latest 返回面板当前数据和历史曲线。
func (s *Service) Latest(hostID string, minutes int) (HostView, error) {
	hostID = normalizeHost(hostID)
	if minutes <= 0 {
		minutes = 30
	}
	view := HostView{HostID: hostID, History: []store.MonitorSample{}, Containers: []store.MonitorSample{}, Processes: []store.MonitorSample{}}
	status, err := s.QueryAgent(hostID)
	if err != nil {
		view.Error = err.Error()
		view.Agent = AgentStatus{HostID: hostID, Status: "error", LastError: err.Error()}
	} else {
		view.Agent = status
	}
	latest, _ := s.store.LatestMonitorHost(hostID)
	if latest.Payload != "" {
		_ = json.Unmarshal([]byte(latest.Payload), &view.Snapshot)
	}
	since := time.Now().Add(-time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	view.History, _ = s.store.ListMonitorSamples(hostID, "host", since, 1000)
	opt, _ := s.GetConfig(hostID)
	view.Containers, _ = s.store.LatestMonitorKind(hostID, "container")
	view.Processes, _ = s.store.LatestMonitorKind(hostID, "process")
	view.Containers = filterCollected(view.Containers, opt)
	view.Processes = filterCollected(view.Processes, opt)
	view.Snapshot.Containers = filterContainerMetrics(view.Snapshot.Containers, opt)
	view.Snapshot.Processes = filterProcessMetrics(view.Snapshot.Processes, opt)
	cursor, _ := s.store.GetMonitorCursor(hostID)
	if cursor.LastError != "" && view.Error == "" {
		view.Error = cursor.LastError
	}
	return view, nil
}
