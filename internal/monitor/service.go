package monitor

import (
	"fmt"
	"sync"
	"time"

	"uterm/internal/session"
	"uterm/internal/store"
	"uterm/internal/terminal"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sync/errgroup"
)

// Service 监控工作台后端。关闭客户端只断开自建 SSH，不停 Agent。
type Service struct {
	store    *store.Store
	pool     *connPool
	app      *application.App
	mu       sync.Mutex
	running  bool
	stopCh   chan struct{}
	interval int
}

// NewService 创建监控服务，并在有持续采集标记时恢复同步。
func NewService(st *store.Store, manager *session.Manager, term *terminal.Service) *Service {
	svc := &Service{
		store:    st,
		pool:     newConnPool(manager, term),
		interval: 5,
	}
	go svc.resumeWanted()
	return svc
}

// SetApp 注入应用实例。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// Close 退出时只关闭监控自建连接。
//
//wails:ignore
func (s *Service) Close() {
	s.StopMonitor(false)
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Service) intervalSec() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interval < 2 {
		return 5
	}
	return s.interval
}

func (s *Service) resumeWanted() {
	time.Sleep(1500 * time.Millisecond)
	list, err := s.store.ListWantRunning()
	if err != nil || len(list) == 0 {
		return
	}
	ids := make([]string, 0, len(list))
	for _, item := range list {
		ids = append(ids, item.HostID)
	}
	_ = s.StartMonitor(ids, s.intervalSec())
}

// StartMonitor 对看板上的主机一起开始采集和同步。
func (s *Service) StartMonitor(hostIDs []string, interval int) error {
	// 1. 记下采集间隔和要监控的主机
	// 2. 给每台主机发启动命令，未安装的继续回退采样
	// 3. 启动后台同步循环；关闭监控页不会走到停止
	if interval < 2 {
		interval = 5
	}
	if interval > 60 {
		interval = 60
	}
	ids := uniqueHosts(hostIDs)
	if len(ids) == 0 {
		return fmt.Errorf("请先添加主机面板")
	}
	s.mu.Lock()
	s.interval = interval
	already := s.running
	if !s.running {
		s.running = true
		s.stopCh = make(chan struct{})
	}
	stopCh := s.stopCh
	s.mu.Unlock()
	for _, id := range ids {
		s.setWantRunning(id, true, "")
		status, err := s.QueryAgent(id)
		if err == nil && (!status.Installed && isLocal(id)) {
			_, _ = s.InstallAgent(id)
			status, _ = s.QueryAgent(id)
		}
		if status.Installed {
			hostInterval := interval
			if cfg, cfgErr := s.GetConfig(id); cfgErr == nil {
				_ = s.applyConfig(id, cfg)
				if cfg.IntervalSec >= 2 {
					hostInterval = cfg.IntervalSec
				}
			}
			_ = s.SetTelemetry(id, true)
			_ = s.StartAgent(id, hostInterval)
		}
	}
	if !already {
		go s.loop(stopCh, ids)
	} else {
		go s.syncAll(ids)
	}
	return nil
}

// StopMonitor 停止同步。stopAgent 为 true 时才向 Agent 发停止命令。
//
//wails:ignore
func (s *Service) StopMonitor(stopAgent bool) {
	s.mu.Lock()
	if s.running && s.stopCh != nil {
		close(s.stopCh)
	}
	s.running = false
	s.stopCh = nil
	s.mu.Unlock()
	if !stopAgent {
		return
	}
	list, _ := s.store.ListWantRunning()
	for _, item := range list {
		_ = s.StopAgent(item.HostID)
	}
}

// StopCollect 用户点击停止监控：停同步并暂停遥测，不停止 Agent 进程。
func (s *Service) StopCollect() error {
	s.StopMonitor(false)
	list, _ := s.store.ListWantRunning()
	for _, item := range list {
		_ = s.SetTelemetry(item.HostID, false)
	}
	return nil
}

// ResetTelemetry 清空远端和本地样本，并重新开启当前主机的遥测。
func (s *Service) ResetTelemetry(hostID string) error {
	// 1. 删除 Agent 样本库并清空本地样本
	// 2. 游标归零后重新打开遥测
	// 3. 若原本在采集，重启 Agent 让它打开新库
	hostID = normalizeHost(hostID)
	if isLocal(hostID) {
		if _, err := s.localAgentCmd("purge"); err != nil {
			return err
		}
	} else {
		client, err := s.pool.Client(hostID)
		if err != nil {
			return err
		}
		home, err := s.remoteHome(client)
		if err != nil {
			return err
		}
		if _, err = s.remoteAgentCmd(client, home, 15*time.Second, "purge"); err != nil {
			return err
		}
	}
	if err := s.store.ClearMonitorSamples(hostID); err != nil {
		return err
	}
	cursor, _ := s.store.GetMonitorCursor(hostID)
	cursor.HostID, cursor.LastSeq, cursor.LastError = hostID, 0, ""
	if err := s.store.SaveMonitorCursor(cursor); err != nil {
		return err
	}
	if err := s.SetTelemetry(hostID, true); err != nil {
		return err
	}
	if cursor.WantRunning {
		// purge 只删样本库文件，正在跑的 Agent 仍握着旧文件，必须重启后才会写入新库
		return s.restartAgent(hostID, s.intervalSec())
	}
	return nil
}

// restartAgent 停掉当前采集进程再拉起，不改变用户的持续采集标记。
func (s *Service) restartAgent(hostID string, interval int) error {
	// 1. 先停旧进程，让它放开已删除的样本库
	// 2. 再按原间隔启动，重新打开当前 metrics.db
	hostID = normalizeHost(hostID)
	if interval < 2 {
		interval = s.intervalSec()
	}
	if isLocal(hostID) {
		_, _ = s.localAgentCmd("stop")
		_, err := s.localAgentCmd("start", "--interval", fmt.Sprintf("%d", interval))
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
	_, _ = s.remoteAgentCmd(client, home, 15*time.Second, "stop")
	_, err = s.startRemoteAgent(client, hostID, interval)
	return err
}

// PauseSync 离开监控页时只停本机同步循环，远端 Agent 继续采集。
//
//wails:ignore
func (s *Service) PauseSync() {
	s.StopMonitor(false)
}

func (s *Service) loop(stopCh <-chan struct{}, hostIDs []string) {
	ticker := time.NewTicker(time.Duration(s.intervalSec()) * time.Second)
	defer ticker.Stop()
	s.syncAll(hostIDs)
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			wanted, _ := s.store.ListWantRunning()
			ids := make([]string, 0, len(wanted))
			for _, item := range wanted {
				ids = append(ids, item.HostID)
			}
			if len(ids) == 0 {
				ids = hostIDs
			}
			s.syncAll(ids)
		}
	}
}

func (s *Service) syncAll(hostIDs []string) {
	group := new(errgroup.Group)
	group.SetLimit(8)
	for _, id := range uniqueHosts(hostIDs) {
		hostID := id
		group.Go(func() error {
			_ = s.SyncHost(hostID)
			return nil
		})
	}
	_ = group.Wait()
}

func uniqueHosts(hostIDs []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(hostIDs))
	for _, id := range hostIDs {
		id = normalizeHost(id)
		if id != localHostID && id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
