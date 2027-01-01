package collector

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const retainHours = 24

type sampleRow struct {
	Seq         int64  `gorm:"primaryKey;autoIncrement;comment:样本序号"`
	CollectedAt string `gorm:"not null;index;comment:采集时间"`
	Payload     string `gorm:"not null;comment:快照 JSON"`
}

func (sampleRow) TableName() string { return "agent_sample" }

// DB Agent 本地样本库。
type DB struct {
	db *gorm.DB
}

// OpenDB 打开或创建 Agent 样本库。
func OpenDB(path string) (*DB, error) {
	// 1. 确保目录仅当前用户可访问
	// 2. 打开纯 Go SQLite
	// 3. 缺表则建表
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	if !db.Migrator().HasTable(&sampleRow{}) {
		if err := db.Migrator().CreateTable(&sampleRow{}); err != nil {
			return nil, err
		}
	}
	_ = os.Chmod(path, 0o600)
	return &DB{db: db}, nil
}

// FileInode 返回样本库文件的 inode。文件不存在时 ok 为 false。
func FileInode(path string) (uint64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return 0, true
	}
	return stat.Ino, true
}

// Close 关闭样本库。
func (d *DB) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Insert 写入一条快照并返回序号。
func (d *DB) Insert(snap Snapshot) (int64, error) {
	raw, err := json.Marshal(snap)
	if err != nil {
		return 0, err
	}
	row := sampleRow{CollectedAt: snap.CollectedAt, Payload: string(raw)}
	if err := d.db.Create(&row).Error; err != nil {
		return 0, err
	}
	return row.Seq, nil
}

// After 按序号拉取增量样本。
func (d *DB) After(seq int64, limit int) ([]Sample, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows := make([]sampleRow, 0)
	if err := d.db.Select("seq", "collected_at", "payload").Where("seq > ?", seq).Order("seq ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Sample, 0, len(rows))
	for _, row := range rows {
		var snap Snapshot
		if err := json.Unmarshal([]byte(row.Payload), &snap); err != nil {
			continue
		}
		out = append(out, Sample{Seq: row.Seq, CollectedAt: row.CollectedAt, Payload: snap})
	}
	return out, nil
}

// LastSeq 返回当前最大序号。
func (d *DB) LastSeq() int64 {
	var seq int64
	_ = d.db.Model(&sampleRow{}).Select("COALESCE(MAX(seq),0)").Scan(&seq).Error
	return seq
}

// Prune 删除超过默认保留期的样本。
func (d *DB) Prune() error {
	return d.PruneHours(retainHours)
}

// PruneHours 按指定小时数删除过期样本。
func (d *DB) PruneHours(hours int) error {
	if hours < 1 {
		hours = retainHours
	}
	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
	return d.db.Where("collected_at < ? AND collected_at <> ?", cutoff, "").Delete(&sampleRow{}).Error
}

// AgentDir 返回当前用户的 Agent 数据目录。
func AgentDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".uterm", "agent")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// AgentDBPath 返回 Agent 样本库路径。
func AgentDBPath() (string, error) {
	dir, err := AgentDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "metrics.db"), nil
}

// LastErrorPath 返回 Agent 最近一次采集错误文件。
func LastErrorPath() (string, error) {
	dir, err := AgentDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "last_error"), nil
}

// WriteLastError 把采集失败写到用户目录，供独立的 status 进程读取。
func WriteLastError(msg string) error {
	path, err := LastErrorPath()
	if err != nil {
		return err
	}
	msg = strings.TrimSpace(msg)
	if msg == "" {
		_ = os.Remove(path)
		return nil
	}
	return os.WriteFile(path, []byte(msg), 0o600)
}

// ReadLastError 读取最近一次采集错误。没有文件时返回空串。
func ReadLastError() string {
	path, err := LastErrorPath()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// PIDPath 返回 Agent pid 文件路径。
func PIDPath() (string, error) {
	dir, err := AgentDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agent.pid"), nil
}

// BinPath 返回用户目录下的 Agent 二进制路径。
func BinPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".uterm", "bin")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "uterm-agent"), nil
}

// Errf 包装采集错误。
func Errf(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}
