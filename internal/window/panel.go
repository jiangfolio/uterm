package window

import (
	"fmt"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const panelReadyTimeout = 6 * time.Second

// isAuxWindow 判断是否为可复用的辅助窗口，主工作窗口关闭时才真正销毁。
func (s *Service) isAuxWindow(name string) bool {
	if name == "settings" || name == "about" || name == "sftp" || name == "hostkey" {
		return true
	}
	return strings.HasPrefix(name, "dlg-")
}

// isPanelReady 判断窗口前端是否已经完成首次展示。
func (s *Service) isPanelReady(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.panelReady[name]
}

// MarkPanelReady 记录前端已就绪，后续再次打开可直接显示。
func (s *Service) MarkPanelReady(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("窗口不存在")
	}
	s.mu.Lock()
	if s.panelReady == nil {
		s.panelReady = map[string]bool{}
	}
	s.panelReady[name] = true
	s.mu.Unlock()
	return nil
}

// watchReady 前端异常时兜底显示，避免窗口一直隐藏。
func (s *Service) watchReady(name string) {
	if name == "" {
		return
	}
	go func() {
		time.Sleep(panelReadyTimeout)
		if s.isPanelReady(name) {
			return
		}
		_ = s.MarkPanelReady(name)
		s.focusNamed(name)
	}()
}

// bindPanelHide 点关闭时隐藏辅助窗口，保留已加载页面以便下次秒开。
func (s *Service) bindPanelHide(win *application.WebviewWindow, name string, onHide func()) {
	if win == nil || name == "" {
		return
	}
	s.mu.Lock()
	delete(s.destroyPanel, name)
	s.mu.Unlock()
	win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		// 1. 应用退出或强制销毁时放行，真正关掉窗口
		// 2. 普通关闭改为隐藏，并通知调用方做取消或复位
		s.mu.Lock()
		destroy := s.destroyAux || s.destroyPanel[name]
		s.mu.Unlock()
		if destroy {
			return
		}
		event.Cancel()
		win.Hide()
		if onHide != nil {
			onHide()
		}
	})
}

// closeNamedWindows 强制销毁指定窗口，绕过隐藏复用逻辑。
func (s *Service) closeNamedWindows(name string) {
	s.mu.Lock()
	if s.destroyPanel == nil {
		s.destroyPanel = map[string]bool{}
	}
	s.destroyPanel[name] = true
	s.mu.Unlock()
	for _, win := range s.namedWindows(name) {
		win.Close()
	}
	s.mu.Lock()
	delete(s.panelReady, name)
	s.mu.Unlock()
}

// hideNamed 隐藏同名窗口，保留页面状态。
func (s *Service) hideNamed(name string) {
	for _, win := range s.namedWindows(name) {
		win.Hide()
	}
}

// workspaceCount 统计仍打开的工作窗口，辅助窗口不计入。
func (s *Service) workspaceCount() int {
	if s.app == nil {
		return 0
	}
	n := 0
	for _, win := range s.app.Window.GetAll() {
		if win == nil || s.isAuxWindow(win.Name()) {
			continue
		}
		n++
	}
	return n
}

// destroyAuxIfLastWorkspace 最后一个工作窗口关闭时销毁隐藏的辅助窗口，避免进程无法退出。
func (s *Service) destroyAuxIfLastWorkspace() {
	if s.workspaceCount() > 1 {
		return
	}
	s.mu.Lock()
	s.destroyAux = true
	s.mu.Unlock()
	if s.app == nil {
		return
	}
	for _, win := range s.app.Window.GetAll() {
		if win == nil || !s.isAuxWindow(win.Name()) {
			continue
		}
		win.Close()
	}
}
