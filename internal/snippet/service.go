package snippet

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"uterm/internal/store"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	maxNameLen    = 128
	maxCommandLen = 16000
	maxRemarkLen  = 500
)

// SaveRequest 片段保存入参。
type SaveRequest struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
	Remark  string `json:"remark"`
	AutoRun bool   `json:"auto_run"`
}

// Service 脚本片段管理。
type Service struct {
	store *store.Store
	app   *application.App
}

// NewService 创建片段服务。
func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

// SetApp 注入应用实例，不暴露给前端。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

func (s *Service) emitChanged() {
	if s.app != nil {
		s.app.Event.Emit("snippets:changed", true)
	}
}

// ListSnippets 返回全部脚本片段。
func (s *Service) ListSnippets() ([]store.Snippet, error) {
	return s.store.ListSnippets()
}

// SaveSnippet 创建或更新脚本片段。
func (s *Service) SaveSnippet(req SaveRequest) (store.Snippet, error) {
	// 1. 去掉首尾空白并校验长度
	// 2. 写入数据库
	// 3. 广播变更供各窗口刷新
	name := strings.TrimSpace(req.Name)
	command := strings.TrimSpace(req.Command)
	remark := strings.TrimSpace(req.Remark)
	if name == "" || command == "" {
		return store.Snippet{}, fmt.Errorf("名称和命令不能为空")
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return store.Snippet{}, fmt.Errorf("名称过长")
	}
	if utf8.RuneCountInString(command) > maxCommandLen {
		return store.Snippet{}, fmt.Errorf("命令过长")
	}
	if utf8.RuneCountInString(remark) > maxRemarkLen {
		return store.Snippet{}, fmt.Errorf("备注过长")
	}
	saved, err := s.store.SaveSnippet(store.Snippet{
		ID:      strings.TrimSpace(req.ID),
		Name:    name,
		Command: command,
		Remark:  remark,
		AutoRun: req.AutoRun,
	})
	if err != nil {
		return store.Snippet{}, err
	}
	s.emitChanged()
	return saved, nil
}

// DeleteSnippet 删除脚本片段。
func (s *Service) DeleteSnippet(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("片段不存在")
	}
	if err := s.store.DeleteSnippet(id); err != nil {
		return err
	}
	s.emitChanged()
	return nil
}
