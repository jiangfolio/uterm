package window

import (
	"fmt"
	"runtime"
	"sync"

	"uterm/internal/ids"
	"uterm/internal/session"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Tab 窗口内标签。
type Tab struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	SessionID string `json:"session_id"`
	HostID    string `json:"host_id"`
}

// State 单个窗口的标签状态。
type State struct {
	WindowID    string `json:"window_id"`
	Tabs        []Tab  `json:"tabs"`
	ActiveTabID string `json:"active_tab_id"`
}

// Service 多窗口与标签归属。
type Service struct {
	app     *application.App
	manager *session.Manager

	mu              sync.Mutex
	windows         map[string]*State
	dialogs         map[string]*dialogState
	forceClose      map[string]bool
	confirmClose    func() bool
	settingsOpening bool
	settingsReady   chan struct{}
	aboutOpening    bool
	aboutReady      chan struct{}
	sftpOpening     bool
	sftpReady       chan struct{}
	panelReady      map[string]bool
	destroyPanel    map[string]bool
	destroyAux      bool
}

// NewService 创建窗口服务。
func NewService(manager *session.Manager, confirmClose func() bool) *Service {
	return &Service{
		manager:      manager,
		windows:      map[string]*State{},
		dialogs:      map[string]*dialogState{},
		forceClose:   map[string]bool{},
		confirmClose: confirmClose,
		panelReady:   map[string]bool{},
		destroyPanel: map[string]bool{},
	}
}

// SetApp 注入应用实例。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

// Platform 返回当前操作系统。
func (s *Service) Platform() string {
	return runtime.GOOS
}

// EnsureMain 初始化主窗口默认标签。
//
//wails:ignore
func (s *Service) EnsureMain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.windows["main"]; ok {
		return
	}
	tab := Tab{ID: ids.New(), Kind: "vaults", Title: "Vaults"}
	s.windows["main"] = &State{
		WindowID:    "main",
		Tabs:        []Tab{tab},
		ActiveTabID: tab.ID,
	}
}

// GetState 返回窗口标签状态。
func (s *Service) GetState(windowID string) (State, error) {
	if windowID == "" {
		windowID = "main"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.windows[windowID]
	if !ok {
		return State{}, fmt.Errorf("窗口不存在")
	}
	copied := *state
	copied.Tabs = append([]Tab(nil), state.Tabs...)
	return copied, nil
}

// SaveState 保存窗口标签状态。
func (s *Service) SaveState(state State) error {
	if state.WindowID == "" {
		return fmt.Errorf("窗口不存在")
	}
	// 1. 主窗口始终保留主机标签
	// 2. 拆出的终端窗口只保留终端标签，不再补成完整工作台
	tabs, activeID := state.Tabs, state.ActiveTabID
	if state.WindowID == "main" {
		tabs, activeID = ensureVaultsTab(state.Tabs, state.ActiveTabID)
	} else {
		tabs, activeID = terminalTabs(state.Tabs, state.ActiveTabID)
	}
	s.mu.Lock()
	s.windows[state.WindowID] = &State{
		WindowID:    state.WindowID,
		Tabs:        tabs,
		ActiveTabID: activeID,
	}
	s.mu.Unlock()
	return nil
}

// terminalTabs 终端窗口只保留已建立会话的终端标签。
func terminalTabs(tabs []Tab, activeID string) ([]Tab, string) {
	out := make([]Tab, 0, len(tabs))
	for _, tab := range tabs {
		if tab.Kind == "terminal" && tab.SessionID != "" {
			out = append(out, tab)
		}
	}
	found := false
	for _, tab := range out {
		if tab.ID == activeID {
			found = true
			break
		}
	}
	if !found && len(out) > 0 {
		activeID = out[0].ID
	}
	if len(out) == 0 {
		activeID = ""
	}
	return out, activeID
}

// ensureVaultsTab 保证主窗口有且仅保留一个主机标签，并放在最前。
func ensureVaultsTab(tabs []Tab, activeID string) ([]Tab, string) {
	var hosts *Tab
	rest := make([]Tab, 0, len(tabs))
	for i := range tabs {
		tab := tabs[i]
		if tab.Kind == "vaults" {
			if hosts == nil {
				copied := tab
				hosts = &copied
			}
			continue
		}
		rest = append(rest, tab)
	}
	if hosts == nil {
		tab := Tab{ID: ids.New(), Kind: "vaults", Title: "Vaults"}
		hosts = &tab
	}
	out := append([]Tab{*hosts}, rest...)
	found := false
	for _, tab := range out {
		if tab.ID == activeID {
			found = true
			break
		}
	}
	if !found {
		activeID = out[0].ID
	}
	return out, activeID
}

func (s *Service) windowOptions(name, url string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:             name,
		Title:            "UTerm",
		Width:            1280,
		Height:           800,
		MinWidth:         900,
		MinHeight:        600,
		URL:              url,
		BackgroundColour: application.NewRGB(18, 20, 24),
		Hidden:           true,
		EnableFileDrop:   true,
	}
}

// bindFileDrop 把系统拖入的文件路径转给前端 SFTP 面板。
func (s *Service) bindFileDrop(win *application.WebviewWindow) {
	if win == nil || s.app == nil {
		return
	}
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		if event == nil || event.Context() == nil {
			return
		}
		target := ""
		if details := event.Context().DropTargetDetails(); details != nil {
			target = details.ElementID
			if target == "" && details.Attributes != nil {
				target = details.Attributes["data-file-drop-target"]
			}
		}
		s.app.Event.Emit("files-dropped", map[string]any{
			"files":  event.Context().DroppedFiles(),
			"target": target,
		})
	})
}

// OpenMain 创建主窗口。
//
//wails:ignore
func (s *Service) OpenMain() *application.WebviewWindow {
	s.EnsureMain()
	win := s.app.Window.NewWithOptions(s.windowOptions("main", "/"))
	s.bindFileDrop(win)
	s.bindClose(win, "main")
	s.watchReady("main")
	return win
}

// OpenWindow 打开一个新的独立窗口，可携带初始标签。
func (s *Service) OpenWindow(tabs []Tab, activeTabID string) (string, error) {
	if s.app == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	id := "win-" + ids.New()[:8]
	// 拆出窗口只承载终端，不附带主机页
	tabs, activeTabID = terminalTabs(tabs, activeTabID)
	if len(tabs) == 0 {
		return "", fmt.Errorf("没有可打开的终端")
	}
	s.mu.Lock()
	s.windows[id] = &State{WindowID: id, Tabs: tabs, ActiveTabID: activeTabID}
	s.mu.Unlock()
	for _, tab := range tabs {
		if tab.SessionID != "" {
			_ = s.manager.Move(tab.SessionID, id)
		}
	}
	win := s.app.Window.NewWithOptions(s.windowOptions(id, "/?window_id="+id))
	s.bindFileDrop(win)
	s.bindClose(win, id)
	s.watchReady(id)
	return id, nil
}

// DetachTab 把标签从原窗口拆到新窗口。
func (s *Service) DetachTab(windowID, tabID string) (string, error) {
	// 1. 从原窗口取出目标标签；只允许拆出已连接的终端
	// 2. 原窗口继续保留主机标签
	// 3. 新窗口只打开这个终端，不复制完整工作台
	s.mu.Lock()
	state, ok := s.windows[windowID]
	if !ok {
		s.mu.Unlock()
		return "", fmt.Errorf("窗口不存在")
	}
	var moved Tab
	remain := make([]Tab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			moved = tab
			continue
		}
		remain = append(remain, tab)
	}
	if moved.ID == "" {
		s.mu.Unlock()
		return "", fmt.Errorf("标签不存在")
	}
	if moved.Kind != "terminal" || moved.SessionID == "" {
		s.mu.Unlock()
		return "", fmt.Errorf("只能把终端拆到新窗口")
	}
	var activeID string
	if windowID == "main" {
		remain, activeID = ensureVaultsTab(remain, state.ActiveTabID)
		if state.ActiveTabID == tabID {
			activeID = remain[0].ID
		}
	} else {
		remain, activeID = terminalTabs(remain, state.ActiveTabID)
	}
	state.Tabs = remain
	state.ActiveTabID = activeID
	emptySource := windowID != "main" && len(remain) == 0
	s.mu.Unlock()

	// 先把会话迁到新窗口，再关空的来源窗口，避免关窗时把会话一起回收
	newID, err := s.OpenWindow([]Tab{moved}, moved.ID)
	if err != nil {
		return "", err
	}
	if emptySource {
		_ = s.ForceClose(windowID)
	}
	if s.app != nil && !emptySource {
		s.app.Event.Emit("window:changed", windowID)
	}
	return newID, nil
}

// CloseWindowSessions 关闭窗口时回收会话。
//
//wails:ignore
func (s *Service) CloseWindowSessions(windowID string) {
	s.manager.CloseWindow(windowID)
	s.mu.Lock()
	delete(s.windows, windowID)
	s.mu.Unlock()
}

func (s *Service) bindClose(win *application.WebviewWindow, windowID string) {
	win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		// 1. 用户已确认关闭则放行
		// 2. 未开启确认或没有活动会话则直接关闭
		// 3. 否则拦住系统关闭，交给前端弹确认框
		s.mu.Lock()
		forced := s.forceClose[windowID]
		s.mu.Unlock()
		if forced {
			return
		}
		if s.confirmClose != nil && !s.confirmClose() {
			return
		}
		if !s.HasActiveSessions(windowID) {
			return
		}
		event.Cancel()
		if s.app != nil {
			s.app.Event.Emit("window:close-request", windowID)
		}
	})
	win.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		s.mu.Lock()
		delete(s.forceClose, windowID)
		s.mu.Unlock()
		s.CloseWindowSessions(windowID)
		s.destroyAuxIfLastWorkspace()
	})
}

// ForceClose 在用户确认后关闭指定窗口。
func (s *Service) ForceClose(windowID string) error {
	// 1. 校验窗口 ID
	// 2. 标记本次关闭已确认，避免再次弹出确认
	// 3. 关闭对应系统窗口
	if windowID == "" {
		return fmt.Errorf("窗口不存在")
	}
	s.mu.Lock()
	s.forceClose[windowID] = true
	s.mu.Unlock()
	wins := s.namedWindows(windowID)
	if len(wins) == 0 {
		return fmt.Errorf("窗口不存在")
	}
	wins[0].Close()
	return nil
}

// HasActiveSessions 判断窗口是否仍有活动会话。
func (s *Service) HasActiveSessions(windowID string) bool {
	state, err := s.GetState(windowID)
	if err != nil {
		return false
	}
	for _, tab := range state.Tabs {
		if tab.SessionID != "" {
			if _, ok := s.manager.Get(tab.SessionID); ok {
				return true
			}
		}
	}
	return false
}
