package window

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"uterm/internal/session"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const dialogWaitTimeout = 3 * time.Second

// DialogSpec 打开独立弹窗时的入参。
type DialogSpec struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Payload string `json:"payload"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// DialogInfo 弹窗窗口读取的内容。
type DialogInfo struct {
	DialogID string `json:"dialog_id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Payload  string `json:"payload"`
}

// DialogResult 弹窗关闭后回传给发起窗口的结果。
type DialogResult struct {
	DialogID string `json:"dialog_id"`
	Kind     string `json:"kind"`
	OK       bool   `json:"ok"`
	Value    string `json:"value"`
}

type dialogState struct {
	info      DialogInfo
	submitted bool
	settled   bool
	promptID  string
	creating  bool
	ready     chan struct{}
}

func (s *Service) panelOptions(name, title, rawURL string, width, height int, resize, onTop bool) application.WebviewWindowOptions {
	if width <= 0 {
		width = 480
	}
	if height <= 0 {
		height = 320
	}
	return application.WebviewWindowOptions{
		Name:             name,
		Title:            title,
		Width:            width,
		Height:           height,
		MinWidth:         width,
		MinHeight:        height,
		DisableResize:    !resize,
		AlwaysOnTop:      onTop,
		URL:              rawURL,
		BackgroundColour: application.NewRGB(255, 255, 255),
		InitialPosition:  application.WindowCentered,
		Hidden:           true,
	}
}

// setNamedTitle 同步系统标题栏上的窗口标题。
func (s *Service) setNamedTitle(name, title string) {
	if title == "" {
		return
	}
	for _, win := range s.namedWindows(name) {
		win.SetTitle(title)
	}
}

// dialogWindowName 返回同类弹窗的固定窗口名，便于查找已打开实例。
func dialogWindowName(kind string) string {
	if kind == "host_key" {
		return "hostkey"
	}
	return "dlg-" + kind
}

// bringToFront 把已有窗口恢复并聚焦到前台。
func (s *Service) bringToFront(win application.Window) {
	if win == nil {
		return
	}
	win.Show()
	win.UnMinimise()
	win.Focus()
}

// namedWindows 返回同名窗口，Wails 允许重复 Name，因此必须扫全量。
func (s *Service) namedWindows(name string) []application.Window {
	if s.app == nil || name == "" {
		return nil
	}
	var found []application.Window
	for _, win := range s.app.Window.GetAll() {
		if win != nil && win.Name() == name {
			found = append(found, win)
		}
	}
	return found
}

// hasNamed 判断指定窗口名是否已有系统窗口。
func (s *Service) hasNamed(name string) bool {
	return len(s.namedWindows(name)) > 0
}

// focusNamed 聚焦指定窗口；前端尚未就绪时先不显示，避免空白窗闪一下。
func (s *Service) focusNamed(name string) bool {
	wins := s.namedWindows(name)
	if len(wins) == 0 {
		return false
	}
	if s.isPanelReady(name) {
		s.bringToFront(wins[0])
	}
	for _, extra := range wins[1:] {
		extra.Hide()
	}
	return true
}

// closeKindWindows 关闭某一类弹窗的全部系统窗口，用于清掉历史多例。
func (s *Service) closeKindWindows(kind, keep string) {
	if s.app == nil {
		return
	}
	s.mu.Lock()
	ids := make([]string, 0)
	for id, item := range s.dialogs {
		if item != nil && item.info.Kind == kind && id != keep {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.closeNamedWindows(id)
	}
}

func (s *Service) findDialogByKindLocked(kind string) string {
	preferred := dialogWindowName(kind)
	if item := s.dialogs[preferred]; item != nil && item.info.Kind == kind {
		return preferred
	}
	for id, item := range s.dialogs {
		if item != nil && item.info.Kind == kind {
			return id
		}
	}
	return ""
}

func closeReady(item *dialogState) {
	if item == nil || item.ready == nil {
		return
	}
	select {
	case <-item.ready:
	default:
		close(item.ready)
	}
	item.creating = false
}

func waitReady(ready <-chan struct{}) {
	if ready == nil {
		return
	}
	select {
	case <-ready:
	case <-time.After(dialogWaitTimeout):
	}
}

// OpenSettings 打开独立设置窗口；已打开则聚焦。
func (s *Service) OpenSettings() error {
	// 1. 已有设置窗口则聚焦，并隐藏同名多余窗口
	// 2. 若正在创建则等待完成后再查一次
	// 3. 否则登记创建中并打开唯一设置窗口
	if s.app == nil {
		return fmt.Errorf("应用未就绪")
	}
	for {
		if s.focusNamed("settings") {
			if s.isPanelReady("settings") {
				s.app.Event.Emit("panel:show", "settings")
			}
			return nil
		}
		s.mu.Lock()
		if s.settingsOpening {
			ready := s.settingsReady
			s.mu.Unlock()
			waitReady(ready)
			continue
		}
		if s.hasNamed("settings") {
			s.mu.Unlock()
			continue
		}
		s.settingsOpening = true
		s.settingsReady = make(chan struct{})
		ready := s.settingsReady
		s.mu.Unlock()

		win := s.app.Window.NewWithOptions(s.panelOptions("settings", "Settings", "/?panel=settings", 980, 680, true, false))
		s.bindPanelHide(win, "settings", nil)
		s.watchReady("settings")

		s.mu.Lock()
		s.settingsOpening = false
		close(ready)
		s.mu.Unlock()
		return nil
	}
}

// OpenAbout 打开独立关于窗口；已打开则聚焦。
func (s *Service) OpenAbout() error {
	// 1. 已有关于窗口则聚焦，并隐藏同名多余窗口
	// 2. 若正在创建则等待完成后再查一次
	// 3. 否则登记创建中并打开唯一关于窗口
	if s.app == nil {
		return fmt.Errorf("应用未就绪")
	}
	for {
		if s.focusNamed("about") {
			if s.isPanelReady("about") {
				s.app.Event.Emit("panel:show", "about")
			}
			return nil
		}
		s.mu.Lock()
		if s.aboutOpening {
			ready := s.aboutReady
			s.mu.Unlock()
			waitReady(ready)
			continue
		}
		if s.hasNamed("about") {
			s.mu.Unlock()
			continue
		}
		s.aboutOpening = true
		s.aboutReady = make(chan struct{})
		ready := s.aboutReady
		s.mu.Unlock()

		win := s.app.Window.NewWithOptions(s.panelOptions("about", "About", "/?panel=about", 420, 620, false, false))
		s.bindPanelHide(win, "about", nil)
		s.watchReady("about")

		s.mu.Lock()
		s.aboutOpening = false
		close(ready)
		s.mu.Unlock()
		return nil
	}
}

// OpenSftp 打开独立 SFTP 窗口；已打开则聚焦，并可通知其连接指定主机。
func (s *Service) OpenSftp(hostID string) error {
	// 1. 已有 SFTP 窗口则聚焦，必要时通知其连接主机
	// 2. 若正在创建则等待完成后再查一次
	// 3. 否则登记创建中并打开唯一 SFTP 窗口
	if s.app == nil {
		return fmt.Errorf("应用未就绪")
	}
	hostID = strings.TrimSpace(hostID)
	rawURL := "/?panel=sftp"
	if hostID != "" {
		rawURL += "&host_id=" + url.QueryEscape(hostID)
	}
	for {
		if s.focusNamed("sftp") {
			if s.isPanelReady("sftp") {
				s.app.Event.Emit("panel:show", "sftp")
			}
			if hostID != "" {
				s.app.Event.Emit("sftp:connect", hostID)
			}
			return nil
		}
		s.mu.Lock()
		if s.sftpOpening {
			ready := s.sftpReady
			s.mu.Unlock()
			waitReady(ready)
			continue
		}
		if s.hasNamed("sftp") {
			s.mu.Unlock()
			continue
		}
		s.sftpOpening = true
		s.sftpReady = make(chan struct{})
		ready := s.sftpReady
		s.mu.Unlock()

		opts := s.panelOptions("sftp", "SFTP", rawURL, 1100, 700, true, false)
		opts.EnableFileDrop = true
		win := s.app.Window.NewWithOptions(opts)
		win.SetMinSize(800, 500)
		s.bindFileDrop(win)
		s.bindPanelHide(win, "sftp", nil)
		s.watchReady("sftp")

		s.mu.Lock()
		s.sftpOpening = false
		close(ready)
		s.mu.Unlock()
		return nil
	}
}

// OpenDialog 打开独立弹窗并返回弹窗 ID。
func (s *Service) OpenDialog(spec DialogSpec) (string, error) {
	// 1. 校验弹窗类型
	// 2. 同类弹窗已打开或正在创建则复用并刷新内容
	// 3. 否则按固定窗口名创建唯一弹窗
	if s.app == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	if spec.Kind == "" {
		return "", fmt.Errorf("弹窗类型无效")
	}

	for {
		id := dialogWindowName(spec.Kind)
		s.mu.Lock()
		if existing := s.findDialogByKindLocked(spec.Kind); existing != "" {
			id = existing
		}
		item := s.dialogs[id]
		if item != nil {
			item.info.Title = spec.Title
			item.info.Payload = spec.Payload
			item.submitted = false
			item.settled = false
			if item.creating {
				ready := item.ready
				s.mu.Unlock()
				waitReady(ready)
				continue
			}
			s.mu.Unlock()
			s.closeKindWindows(spec.Kind, id)
			if s.hasNamed(id) {
				s.setNamedTitle(id, spec.Title)
				s.app.Event.Emit("dialog:refresh", id)
				s.focusNamed(id)
				return id, nil
			}
			s.mu.Lock()
			if current := s.dialogs[id]; current != nil && !current.creating {
				delete(s.dialogs, id)
			}
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		if s.focusNamed(id) {
			s.mu.Lock()
			if s.dialogs[id] == nil {
				s.dialogs[id] = &dialogState{info: DialogInfo{DialogID: id, Kind: spec.Kind, Title: spec.Title, Payload: spec.Payload}}
			} else {
				s.dialogs[id].info.Title = spec.Title
				s.dialogs[id].info.Payload = spec.Payload
				s.dialogs[id].submitted = false
				s.dialogs[id].settled = false
			}
			s.mu.Unlock()
			s.closeKindWindows(spec.Kind, id)
			s.setNamedTitle(id, spec.Title)
			s.app.Event.Emit("dialog:refresh", id)
			s.focusNamed(id)
			return id, nil
		}

		s.mu.Lock()
		if s.dialogs[id] != nil || s.findDialogByKindLocked(spec.Kind) != "" || s.hasNamed(id) {
			s.mu.Unlock()
			continue
		}
		ready := make(chan struct{})
		s.dialogs[id] = &dialogState{
			info:     DialogInfo{DialogID: id, Kind: spec.Kind, Title: spec.Title, Payload: spec.Payload},
			creating: true,
			ready:    ready,
		}
		s.mu.Unlock()

		width, height, resize := dialogSize(spec)
		rawURL := "/?panel=dialog&dialog_id=" + url.QueryEscape(id) + "&kind=" + url.QueryEscape(spec.Kind)
		win := s.app.Window.NewWithOptions(s.panelOptions(id, spec.Title, rawURL, width, height, resize, true))
		s.bindDialogClose(win, id)
		s.watchReady(id)
		s.closeKindWindows(spec.Kind, id)

		s.mu.Lock()
		if current := s.dialogs[id]; current != nil {
			closeReady(current)
		} else {
			close(ready)
		}
		s.mu.Unlock()
		return id, nil
	}
}

func dialogSize(spec DialogSpec) (int, int, bool) {
	width, height, resize := spec.Width, spec.Height, false
	switch spec.Kind {
	case "file_editor":
		if width <= 0 {
			width = 960
		}
		if height <= 0 {
			height = 680
		}
		resize = true
	case "snippet_editor":
		if width <= 0 {
			width = 560
		}
		if height <= 0 {
			height = 460
		}
		resize = true
	case "host_editor":
		if width <= 0 {
			width = 700
		}
		if height <= 0 {
			height = 520
		}
		resize = true
	case "host_picker":
		if width <= 0 {
			width = 480
		}
		if height <= 0 {
			height = 500
		}
		resize = true
	case "host_key":
		if width <= 0 {
			width = 520
		}
		if height <= 0 {
			height = 340
		}
	case "confirm":
		if width <= 0 {
			width = 520
		}
		if height <= 0 {
			height = 280
		}
	default:
		if width <= 0 {
			width = 480
		}
		if height <= 0 {
			height = 240
		}
	}
	return width, height, resize
}

// GetDialog 返回弹窗内容。
func (s *Service) GetDialog(dialogID string) (DialogInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.dialogs[dialogID]
	if !ok {
		return DialogInfo{}, fmt.Errorf("弹窗不存在")
	}
	return item.info, nil
}

// SubmitDialog 提交弹窗结果并隐藏窗口，页面留着下次复用。
func (s *Service) SubmitDialog(result DialogResult) error {
	// 1. 标记已提交，避免隐藏时再发一次取消
	// 2. 指纹弹窗同步唤醒等待中的 SSH 握手
	// 3. 通知发起窗口并隐藏弹窗
	if result.DialogID == "" {
		return fmt.Errorf("弹窗不存在")
	}
	s.mu.Lock()
	item, ok := s.dialogs[result.DialogID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("弹窗不存在")
	}
	item.submitted = true
	item.settled = true
	kind := item.info.Kind
	promptID := item.promptID
	s.mu.Unlock()

	result.Kind = kind
	if kind == "host_key" && promptID != "" {
		s.manager.ResolveHostKey(promptID, result.OK)
	}
	if s.app != nil {
		s.app.Event.Emit("dialog:result", result)
		s.hideNamed(result.DialogID)
	}
	return nil
}

// OpenHostKeyDialog 打开主机指纹确认窗口。
//
//wails:ignore
func (s *Service) OpenHostKeyDialog(prompt session.HostKeyPrompt) {
	// 1. 已有指纹窗口则更新内容并聚焦
	// 2. 正在创建则等待后重试
	// 3. 否则创建唯一 hostkey 窗口
	if s.app == nil {
		return
	}
	raw, _ := json.Marshal(prompt)
	id := "hostkey"
	for {
		s.mu.Lock()
		item := s.dialogs[id]
		if item != nil {
			item.info.Title = "Host key"
			item.info.Payload = string(raw)
			item.promptID = prompt.PromptID
			item.submitted = false
			item.settled = false
			if item.creating {
				ready := item.ready
				s.mu.Unlock()
				waitReady(ready)
				continue
			}
			s.mu.Unlock()
			if s.hasNamed(id) {
				s.app.Event.Emit("dialog:refresh", id)
				s.focusNamed(id)
				return
			}
			s.mu.Lock()
			if current := s.dialogs[id]; current != nil && !current.creating {
				delete(s.dialogs, id)
			}
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		if s.hasNamed(id) {
			s.mu.Lock()
			s.dialogs[id] = &dialogState{
				info:     DialogInfo{DialogID: id, Kind: "host_key", Title: "Host key", Payload: string(raw)},
				promptID: prompt.PromptID,
			}
			s.mu.Unlock()
			s.app.Event.Emit("dialog:refresh", id)
			s.focusNamed(id)
			return
		}
		s.mu.Lock()
		if s.dialogs[id] != nil || s.hasNamed(id) {
			s.mu.Unlock()
			continue
		}
		ready := make(chan struct{})
		s.dialogs[id] = &dialogState{
			info:     DialogInfo{DialogID: id, Kind: "host_key", Title: "Host key", Payload: string(raw)},
			promptID: prompt.PromptID,
			creating: true,
			ready:    ready,
		}
		s.mu.Unlock()

		win := s.app.Window.NewWithOptions(s.panelOptions(id, "Host key", "/?panel=dialog&dialog_id=hostkey&kind=host_key", 520, 340, false, true))
		s.bindDialogClose(win, id)
		s.watchReady(id)

		s.mu.Lock()
		if current := s.dialogs[id]; current != nil {
			closeReady(current)
		} else {
			close(ready)
		}
		s.mu.Unlock()
		return
	}
}

func (s *Service) bindDialogClose(win *application.WebviewWindow, dialogID string) {
	s.bindPanelHide(win, dialogID, func() {
		s.cancelDialog(dialogID)
	})
	win.OnWindowEvent(events.Common.WindowClosing, func(event *application.WindowEvent) {
		s.finishDialog(dialogID)
	})
}

// cancelDialog 用户关掉弹窗时按取消回传，窗口本身隐藏复用。
func (s *Service) cancelDialog(dialogID string) {
	s.mu.Lock()
	item, ok := s.dialogs[dialogID]
	if !ok {
		s.mu.Unlock()
		return
	}
	if item.settled {
		s.mu.Unlock()
		return
	}
	item.settled = true
	kind := item.info.Kind
	promptID := item.promptID
	s.mu.Unlock()
	if kind == "host_key" && promptID != "" {
		s.manager.ResolveHostKey(promptID, false)
	}
	if s.app != nil {
		s.app.Event.Emit("dialog:result", DialogResult{DialogID: dialogID, Kind: kind, OK: false})
	}
}

func (s *Service) finishDialog(dialogID string) {
	s.mu.Lock()
	item, ok := s.dialogs[dialogID]
	if !ok {
		s.mu.Unlock()
		return
	}
	delete(s.dialogs, dialogID)
	closeReady(item)
	settled := item.settled
	kind := item.info.Kind
	promptID := item.promptID
	s.mu.Unlock()
	if settled {
		return
	}
	if kind == "host_key" && promptID != "" {
		s.manager.ResolveHostKey(promptID, false)
	}
	if s.app != nil {
		s.app.Event.Emit("dialog:result", DialogResult{DialogID: dialogID, Kind: kind, OK: false})
	}
}
