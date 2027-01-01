package store

import (
	"fmt"
	"time"

	"gorm.io/gorm/clause"
)

const monitorRetainHours = 24
const monitorBatchSize = 1000

// MonitorSample 本地监控样本。
type MonitorSample struct {
	ID              int64   `gorm:"primaryKey;autoIncrement;comment:主键" json:"id"`
	HostID          string  `gorm:"not null;index:idx_monitor_host_time;uniqueIndex:idx_monitor_idem;size:64;comment:主机 ID，local 表示本机" json:"host_id"`
	Kind            string  `gorm:"not null;uniqueIndex:idx_monitor_idem;size:16;comment:样本类型：host / container / process" json:"kind"`
	Name            string  `gorm:"not null;default:'';uniqueIndex:idx_monitor_idem;size:128;comment:容器名、进程名或空" json:"name"`
	RemoteSeq       int64   `gorm:"not null;default:0;uniqueIndex:idx_monitor_idem;comment:远端样本序号，回退采样为 0" json:"remote_seq"`
	CollectedAt     string  `gorm:"not null;index:idx_monitor_host_time;uniqueIndex:idx_monitor_idem;comment:采集时间" json:"collected_at"`
	CPUPercent      float64 `gorm:"not null;default:0;comment:CPU 使用率" json:"cpu_percent"`
	MemPercent      float64 `gorm:"not null;default:0;comment:内存使用率" json:"mem_percent"`
	MemUsed         uint64  `gorm:"not null;default:0;comment:已用内存字节" json:"mem_used"`
	MemTotal        uint64  `gorm:"not null;default:0;comment:内存总量字节" json:"mem_total"`
	Load1           float64 `gorm:"not null;default:0;comment:1 分钟负载" json:"load1"`
	DiskUsedPercent float64 `gorm:"not null;default:0;comment:磁盘使用率" json:"disk_used_percent"`
	DiskRead        uint64  `gorm:"not null;default:0;comment:磁盘累计读字节" json:"disk_read"`
	DiskWrite       uint64  `gorm:"not null;default:0;comment:磁盘累计写字节" json:"disk_write"`
	NetRecv         uint64  `gorm:"not null;default:0;comment:网络累计接收字节" json:"net_recv"`
	NetSent         uint64  `gorm:"not null;default:0;comment:网络累计发送字节" json:"net_sent"`
	Payload         string  `gorm:"not null;default:'';comment:完整快照 JSON，仅 host 行保存" json:"payload"`
}

// TableName 指定监控样本表名。
func (MonitorSample) TableName() string { return "monitor_sample" }

// MonitorCursor 记录每台主机的同步进度和期望运行状态。
type MonitorCursor struct {
	HostID       string `gorm:"primaryKey;size:64;comment:主机 ID" json:"host_id"`
	LastSeq      int64  `gorm:"not null;default:0;comment:已同步的远端最大序号" json:"last_seq"`
	WantRunning  bool   `gorm:"not null;default:false;comment:用户是否要求持续采集" json:"want_running"`
	AgentVersion string `gorm:"not null;default:'';comment:最近一次看到的 Agent 版本" json:"agent_version"`
	Status       string `gorm:"not null;default:'';comment:最近状态" json:"status"`
	LastError    string `gorm:"not null;default:'';comment:最近错误" json:"last_error"`
	UpdateTime   string `gorm:"not null;comment:更新时间" json:"update_time"`
}

// TableName 指定监控游标表名。
func (MonitorCursor) TableName() string { return "monitor_cursor" }

// InsertMonitorSamples 幂等写入样本，单批不超过 1000 行。
func (s *Store) InsertMonitorSamples(rows []MonitorSample) error {
	// 1. 空列表直接返回
	// 2. 按 1000 行分批，冲突序号忽略，保证回补可重复执行
	// 3. 每批成功后再写下一批
	if len(rows) == 0 {
		return nil
	}
	for start := 0; start < len(rows); start += monitorBatchSize {
		end := start + monitorBatchSize
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		if err := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

// ClearMonitorSamples 删除指定主机的本地遥测样本。
func (s *Store) ClearMonitorSamples(hostID string) error {
	return s.db.Where("host_id = ?", hostID).Delete(&MonitorSample{}).Error
}

// ListMonitorSamples 按主机、类型和时间读取样本。
func (s *Store) ListMonitorSamples(hostID, kind, since string, limit int) ([]MonitorSample, error) {
	if hostID == "" {
		return []MonitorSample{}, nil
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	query := s.db.Select(
		"id", "host_id", "kind", "name", "remote_seq", "collected_at",
		"cpu_percent", "mem_percent", "mem_used", "mem_total", "load1",
		"disk_used_percent", "disk_read", "disk_write", "net_recv", "net_sent", "payload",
	).Where("host_id = ?", hostID)
	if kind != "" {
		query = query.Where("kind = ?", kind)
	}
	if since != "" {
		query = query.Where("collected_at >= ?", since)
	}
	out := make([]MonitorSample, 0)
	err := query.Order("collected_at ASC, id ASC").Limit(limit).Find(&out).Error
	return out, err
}

// LatestMonitorHost 返回某主机最新一条 host 样本。
func (s *Store) LatestMonitorHost(hostID string) (MonitorSample, error) {
	var item MonitorSample
	err := s.db.Select(
		"id", "host_id", "kind", "name", "remote_seq", "collected_at",
		"cpu_percent", "mem_percent", "mem_used", "mem_total", "load1",
		"disk_used_percent", "disk_read", "disk_write", "net_recv", "net_sent", "payload",
	).Where("host_id = ? AND kind = ?", hostID, "host").Order("collected_at DESC, id DESC").Limit(1).Find(&item).Error
	return item, err
}

// LatestMonitorKind 返回某主机某类型最新一批样本。
func (s *Store) LatestMonitorKind(hostID, kind string) ([]MonitorSample, error) {
	latest, err := s.LatestMonitorHost(hostID)
	if err != nil {
		return nil, err
	}
	if latest.CollectedAt == "" {
		return []MonitorSample{}, nil
	}
	out := make([]MonitorSample, 0)
	err = s.db.Select(
		"id", "host_id", "kind", "name", "remote_seq", "collected_at",
		"cpu_percent", "mem_percent", "mem_used", "mem_total", "load1",
		"disk_used_percent", "disk_read", "disk_write", "net_recv", "net_sent", "payload",
	).Where("host_id = ? AND kind = ? AND collected_at = ?", hostID, kind, latest.CollectedAt).Order("cpu_percent DESC").Find(&out).Error
	return out, err
}

// ListMonitorExport 导出用：按主机列表读取样本。
func (s *Store) ListMonitorExport(hostIDs []string, since string) ([]MonitorSample, error) {
	if len(hostIDs) == 0 {
		return []MonitorSample{}, nil
	}
	out := make([]MonitorSample, 0)
	query := s.db.Select(
		"id", "host_id", "kind", "name", "remote_seq", "collected_at",
		"cpu_percent", "mem_percent", "mem_used", "mem_total", "load1",
		"disk_used_percent", "disk_read", "disk_write", "net_recv", "net_sent",
	).Where("host_id IN ?", hostIDs)
	if since != "" {
		query = query.Where("collected_at >= ?", since)
	}
	err := query.Order("host_id ASC, collected_at ASC, id ASC").Find(&out).Error
	return out, err
}

// GetMonitorCursor 读取同步游标，没有记录时返回零值。
func (s *Store) GetMonitorCursor(hostID string) (MonitorCursor, error) {
	var item MonitorCursor
	err := s.db.Where("host_id = ?", hostID).Limit(1).Find(&item).Error
	return item, err
}

// SaveMonitorCursor 写入同步游标。
func (s *Store) SaveMonitorCursor(item MonitorCursor) error {
	if item.HostID == "" {
		return fmt.Errorf("主机不能为空")
	}
	item.UpdateTime = nowText()
	return s.db.Save(&item).Error
}

// ListWantRunning 返回用户要求持续采集的主机。
func (s *Store) ListWantRunning() ([]MonitorCursor, error) {
	out := make([]MonitorCursor, 0)
	err := s.db.Select("host_id", "last_seq", "want_running", "agent_version", "status", "last_error", "update_time").
		Where("want_running = ? AND host_id <> ?", true, "").Find(&out).Error
	return out, err
}

// PruneMonitorSamples 分批删除超过保留期的本地样本。
func (s *Store) PruneMonitorSamples() error {
	cutoff := time.Now().Add(-monitorRetainHours * time.Hour).Format(time.RFC3339)
	for {
		ids := make([]int64, 0, monitorBatchSize)
		if err := s.db.Model(&MonitorSample{}).Where("collected_at < ? AND collected_at <> ?", cutoff, "").Limit(monitorBatchSize).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := s.db.Where("id IN ?", ids).Delete(&MonitorSample{}).Error; err != nil {
			return err
		}
		if len(ids) < monitorBatchSize {
			return nil
		}
	}
}
