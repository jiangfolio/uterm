package store

import (
	"errors"
	"fmt"
	"time"

	"uterm/internal/ids"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// Store 封装 GORM 访问。
type Store struct {
	db *gorm.DB
}

// HostGroup 主机分组。
type HostGroup struct {
	ID         string `gorm:"primaryKey;size:64;comment:主键" json:"id"`
	Name       string `gorm:"not null;comment:分组名称" json:"name"`
	SortOrder  int    `gorm:"not null;default:0;comment:排序值" json:"sort_order"`
	CreateTime string `gorm:"not null;comment:创建时间" json:"-"`
	UpdateTime string `gorm:"not null;comment:更新时间" json:"-"`
}

// TableName 指定分组表名。
func (HostGroup) TableName() string { return "host_group" }

// Host 主机记录，不含明文密钥。
type Host struct {
	ID              string `gorm:"primaryKey;size:64;comment:主键" json:"id"`
	GroupID         string `gorm:"not null;default:'';index;comment:所属分组 ID，空表示未分组" json:"group_id"`
	Name            string `gorm:"not null;comment:显示名称" json:"name"`
	Address         string `gorm:"not null;comment:主机地址" json:"address"`
	Port            int    `gorm:"not null;default:22;comment:SSH 端口" json:"port"`
	Username        string `gorm:"not null;comment:登录用户名" json:"username"`
	AuthType        string `gorm:"not null;comment:认证方式：password / private_key / agent" json:"auth_type"`
	PrivateKeyPath  string `gorm:"not null;default:'';comment:私钥文件路径" json:"private_key_path"`
	Remark          string `gorm:"not null;default:'';comment:备注" json:"remark"`
	OsID            string `gorm:"column:os_id;not null;default:'';comment:最近一次 SSH 探测到的系统标识" json:"os_id"`
	LastConnectedAt string `gorm:"not null;default:'';index;comment:最近连接时间" json:"last_connected_at"`
	CreateTime      string `gorm:"not null;comment:创建时间" json:"-"`
	UpdateTime      string `gorm:"not null;comment:更新时间" json:"-"`
	HasPassword     bool   `gorm:"-" json:"has_password"`
	HasPassphrase   bool   `gorm:"-" json:"has_passphrase"`
}

// TableName 指定主机表名。
func (Host) TableName() string { return "host" }

// HostSecret 主机加密凭据。
type HostSecret struct {
	HostID           string `gorm:"primaryKey;size:64;comment:主机 ID" json:"-"`
	PasswordCipher   string `gorm:"not null;default:'';comment:加密后的登录密码" json:"-"`
	PassphraseCipher string `gorm:"not null;default:'';comment:加密后的私钥口令" json:"-"`
}

// TableName 指定凭据表名。
func (HostSecret) TableName() string { return "host_secret" }

// KnownHost 已信任主机指纹。
type KnownHost struct {
	ID          string `gorm:"primaryKey;size:64;comment:主键" json:"id"`
	Address     string `gorm:"not null;uniqueIndex:idx_known_host_addr_port;comment:主机地址" json:"address"`
	Port        int    `gorm:"not null;uniqueIndex:idx_known_host_addr_port;comment:SSH 端口" json:"port"`
	Fingerprint string `gorm:"not null;comment:SHA256 指纹" json:"fingerprint"`
	KeyType     string `gorm:"not null;comment:主机密钥类型" json:"key_type"`
	CreateTime  string `gorm:"not null;comment:创建时间" json:"-"`
}

// TableName 指定指纹表名。
func (KnownHost) TableName() string { return "known_host" }

// Setting 本地配置项。
type Setting struct {
	Key   string `gorm:"primaryKey;comment:配置键" json:"key"`
	Value string `gorm:"not null;comment:配置值" json:"value"`
}

// TableName 指定配置表名。
func (Setting) TableName() string { return "setting" }

// Snippet 终端脚本片段。
type Snippet struct {
	ID         string `gorm:"primaryKey;size:64;comment:主键" json:"id"`
	Name       string `gorm:"not null;comment:显示名称" json:"name"`
	Command    string `gorm:"not null;comment:命令正文" json:"command"`
	Remark     string `gorm:"not null;default:'';comment:备注" json:"remark"`
	AutoRun    bool   `gorm:"column:auto_run;not null;default:true;comment:是否立刻执行" json:"auto_run"`
	CreateTime string `gorm:"not null;comment:创建时间" json:"-"`
	UpdateTime string `gorm:"not null;comment:更新时间" json:"-"`
}

// TableName 指定片段表名。
func (Snippet) TableName() string { return "snippet" }

// Open 打开数据库并执行迁移。
func Open(dbPath string) (*Store, error) {
	// 1. 用纯 Go SQLite 驱动打开 GORM
	// 2. 启用外键
	// 3. AutoMigrate 同步表结构
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.Exec("PRAGMA foreign_keys = ON").Error; err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := migrateSchema(db); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("迁移失败: %w", err)
	}
	return &Store{db: db}, nil
}

// Close 关闭数据库。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// migrateSchema 仅在缺表时建表，避免 SQLite 重建已有表时触发非空约束失败。
func migrateSchema(db *gorm.DB) error {
	// 1. 缺表则按模型建表，已有表不重建，含脚本片段表和监控样本表
	// 2. 旧 host 表补上系统标识列，供 SSH 探测结果落盘
	// 3. 旧 snippet 表补上是否立刻执行列，已有片段默认立刻执行
	models := []any{&HostGroup{}, &Host{}, &HostSecret{}, &KnownHost{}, &Setting{}, &Snippet{}, &MonitorSample{}, &MonitorCursor{}}
	for _, model := range models {
		if db.Migrator().HasTable(model) {
			continue
		}
		if err := db.Migrator().CreateTable(model); err != nil {
			return err
		}
	}
	if db.Migrator().HasTable(&Host{}) && !db.Migrator().HasColumn(&Host{}, "os_id") {
		if err := db.Migrator().AddColumn(&Host{}, "OsID"); err != nil {
			return err
		}
	}
	if db.Migrator().HasTable(&Snippet{}) && !db.Migrator().HasColumn(&Snippet{}, "auto_run") {
		if err := db.Migrator().AddColumn(&Snippet{}, "AutoRun"); err != nil {
			return err
		}
		// 4. 旧片段原先都会立刻执行，补列后统一写成 true
		if err := db.Model(&Snippet{}).Where("id <> ?", "").Update("auto_run", true).Error; err != nil {
			return err
		}
	}
	return nil
}

func nowText() string {
	return time.Now().Format(time.RFC3339)
}

func fillHostFlags(item *Host, secret HostSecret) {
	item.HasPassword = secret.PasswordCipher != ""
	item.HasPassphrase = secret.PassphraseCipher != ""
}

// ListGroups 返回全部分组。
func (s *Store) ListGroups() ([]HostGroup, error) {
	out := make([]HostGroup, 0)
	err := s.db.Select("id", "name", "sort_order").Order("sort_order ASC, name ASC").Find(&out).Error
	return out, err
}

// CreateGroup 新建分组。
func (s *Store) CreateGroup(name string) (HostGroup, error) {
	now := nowText()
	item := HostGroup{ID: ids.New(), Name: name, SortOrder: 0, CreateTime: now, UpdateTime: now}
	return item, s.db.Create(&item).Error
}

// UpdateGroup 更新分组名称。
func (s *Store) UpdateGroup(id, name string) error {
	res := s.db.Model(&HostGroup{}).Where("id = ?", id).Updates(map[string]any{
		"name":        name,
		"update_time": nowText(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("分组不存在")
	}
	return nil
}

// DeleteGroup 删除分组，组内主机改为未分组。
func (s *Store) DeleteGroup(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Host{}).Where("group_id = ?", id).Updates(map[string]any{
			"group_id":    "",
			"update_time": nowText(),
		}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&HostGroup{}).Error
	})
}

func (s *Store) attachSecrets(hosts []Host) error {
	if len(hosts) == 0 {
		return nil
	}
	ids := make([]string, 0, len(hosts))
	for _, item := range hosts {
		ids = append(ids, item.ID)
	}
	secrets := make([]HostSecret, 0)
	if err := s.db.Select("host_id", "password_cipher", "passphrase_cipher").Where("host_id IN ?", ids).Find(&secrets).Error; err != nil {
		return err
	}
	index := map[string]HostSecret{}
	for _, secret := range secrets {
		index[secret.HostID] = secret
	}
	for i := range hosts {
		fillHostFlags(&hosts[i], index[hosts[i].ID])
	}
	return nil
}

// ListHosts 列出主机，keyword 为空则返回全部。
func (s *Store) ListHosts(keyword string) ([]Host, error) {
	// 1. 按关键字过滤名称、地址、用户名
	// 2. 按最近连接与名称排序
	// 3. 批量补齐是否已保存凭据
	query := s.db.Model(&Host{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR address LIKE ? OR username LIKE ?", like, like, like)
	}
	out := make([]Host, 0)
	if err := query.Order("last_connected_at DESC, name ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	if err := s.attachSecrets(out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetHost 按 ID 读取主机。
func (s *Store) GetHost(id string) (Host, error) {
	var item Host
	err := s.db.Where("id = ?", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Host{}, fmt.Errorf("主机不存在")
	}
	if err != nil {
		return Host{}, err
	}
	secret, err := s.GetSecret(id)
	if err != nil {
		return Host{}, err
	}
	fillHostFlags(&item, secret)
	return item, nil
}

// SaveHost 创建或更新主机及其加密凭据。password/passphrase 为 nil 表示不改密文。
func (s *Store) SaveHost(item Host, passwordCipher, passphraseCipher *string) (Host, error) {
	// 1. 校验必填字段；名称为空时用地址，并补默认端口
	// 2. 无 ID 则插入，有 ID 则按主键更新
	// 3. 按需写入密钥表，未传密文时保留原值
	if item.Name == "" {
		item.Name = item.Address
	}
	if item.Address == "" || item.Username == "" {
		return Host{}, fmt.Errorf("地址和用户名不能为空")
	}
	if item.Port <= 0 {
		item.Port = 22
	}
	if item.AuthType == "" {
		item.AuthType = "password"
	}
	now := nowText()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if item.ID == "" {
			item.ID = ids.New()
			item.CreateTime = now
			item.UpdateTime = now
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		} else {
			res := tx.Model(&Host{}).Where("id = ?", item.ID).Updates(map[string]any{
				"group_id":         item.GroupID,
				"name":             item.Name,
				"address":          item.Address,
				"port":             item.Port,
				"username":         item.Username,
				"auth_type":        item.AuthType,
				"private_key_path": item.PrivateKeyPath,
				"remark":           item.Remark,
				"update_time":      now,
			})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return fmt.Errorf("主机不存在")
			}
		}
		if passwordCipher == nil && passphraseCipher == nil {
			return nil
		}
		var current HostSecret
		err := tx.Where("host_id = ?", item.ID).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		current.HostID = item.ID
		if passwordCipher != nil {
			current.PasswordCipher = *passwordCipher
		}
		if passphraseCipher != nil {
			current.PassphraseCipher = *passphraseCipher
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "host_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"password_cipher", "passphrase_cipher"}),
		}).Create(&current).Error
	})
	if err != nil {
		return Host{}, err
	}
	return s.GetHost(item.ID)
}

// DeleteHost 删除主机及密钥。
func (s *Store) DeleteHost(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ?", id).Delete(&Host{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("主机不存在")
		}
		return tx.Where("host_id = ?", id).Delete(&HostSecret{}).Error
	})
}

// GetSecret 读取主机加密凭据。
func (s *Store) GetSecret(hostID string) (HostSecret, error) {
	var item HostSecret
	err := s.db.Where("host_id = ?", hostID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return HostSecret{HostID: hostID}, nil
	}
	return item, err
}

// TouchHost 更新最近连接时间。
func (s *Store) TouchHost(id string) error {
	now := nowText()
	return s.db.Model(&Host{}).Where("id = ?", id).Updates(map[string]any{
		"last_connected_at": now,
		"update_time":       now,
	}).Error
}

// SaveHostOS 记录 SSH 探测到的系统标识。
func (s *Store) SaveHostOS(id, osID string) error {
	// 1. 主机或系统标识为空则不写库
	// 2. 按主键更新 os_id，不影响用户编辑的其它字段
	if id == "" || osID == "" {
		return nil
	}
	return s.db.Model(&Host{}).Where("id = ?", id).Updates(map[string]any{
		"os_id":       osID,
		"update_time": nowText(),
	}).Error
}

// GetKnownHost 按地址端口查询已信任指纹。
func (s *Store) GetKnownHost(address string, port int) (*KnownHost, error) {
	var item KnownHost
	err := s.db.Where("address = ? AND port = ?", address, port).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// SaveKnownHost 写入或更新主机指纹。
func (s *Store) SaveKnownHost(address string, port int, fingerprint, keyType string) error {
	item := KnownHost{
		ID:          ids.New(),
		Address:     address,
		Port:        port,
		Fingerprint: fingerprint,
		KeyType:     keyType,
		CreateTime:  nowText(),
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "address"}, {Name: "port"}},
		DoUpdates: clause.AssignmentColumns([]string{"fingerprint", "key_type"}),
	}).Create(&item).Error
}

// GetSetting 读取配置，不存在返回空字符串。
func (s *Store) GetSetting(key string) (string, error) {
	var item Setting
	err := s.db.Where("key = ?", key).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return item.Value, err
}

// SetSetting 写入配置。
func (s *Store) SetSetting(key, value string) error {
	item := Setting{Key: key, Value: value}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&item).Error
}

// ListSettings 返回全部配置。
func (s *Store) ListSettings() (map[string]string, error) {
	rows := make([]Setting, 0)
	if err := s.db.Select("key", "value").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, item := range rows {
		out[item.Key] = item.Value
	}
	return out, nil
}

// ListSnippets 列出全部脚本片段。
func (s *Store) ListSnippets() ([]Snippet, error) {
	out := make([]Snippet, 0)
	err := s.db.Select("id", "name", "command", "remark", "auto_run").Order("name ASC").Find(&out).Error
	return out, err
}

// GetSnippet 按 ID 读取片段。
func (s *Store) GetSnippet(id string) (Snippet, error) {
	var item Snippet
	err := s.db.Select("id", "name", "command", "remark", "auto_run").Where("id = ?", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Snippet{}, fmt.Errorf("片段不存在")
	}
	return item, err
}

// SaveSnippet 创建或更新脚本片段。
func (s *Store) SaveSnippet(item Snippet) (Snippet, error) {
	// 1. 校验必填字段
	// 2. 无 ID 则插入，并回写 auto_run，避免 false 被默认值覆盖
	// 3. 有 ID 则按主键更新名称、命令、备注和执行方式
	if item.Name == "" || item.Command == "" {
		return Snippet{}, fmt.Errorf("名称和命令不能为空")
	}
	now := nowText()
	if item.ID == "" {
		item.ID = ids.New()
		item.CreateTime = now
		item.UpdateTime = now
		// 先记下真实执行方式，避免 Create 把 false 回填成库默认 true
		autoRun := item.AutoRun
		if err := s.db.Create(&item).Error; err != nil {
			return Snippet{}, err
		}
		if err := s.db.Model(&Snippet{}).Where("id = ?", item.ID).Updates(map[string]any{"auto_run": autoRun}).Error; err != nil {
			return Snippet{}, err
		}
		return s.GetSnippet(item.ID)
	}
	res := s.db.Model(&Snippet{}).Where("id = ?", item.ID).Updates(map[string]any{
		"name":        item.Name,
		"command":     item.Command,
		"remark":      item.Remark,
		"auto_run":    item.AutoRun,
		"update_time": now,
	})
	if res.Error != nil {
		return Snippet{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Snippet{}, fmt.Errorf("片段不存在")
	}
	return s.GetSnippet(item.ID)
}

// DeleteSnippet 删除脚本片段。
func (s *Store) DeleteSnippet(id string) error {
	res := s.db.Where("id = ?", id).Delete(&Snippet{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("片段不存在")
	}
	return nil
}
