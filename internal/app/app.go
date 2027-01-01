package app

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"uterm/internal/agent"
	"uterm/internal/crypto"
	"uterm/internal/docker"
	"uterm/internal/host"
	"uterm/internal/monitor"
	"uterm/internal/paths"
	"uterm/internal/session"
	"uterm/internal/settings"
	"uterm/internal/sftp"
	"uterm/internal/snippet"
	"uterm/internal/store"
	"uterm/internal/terminal"
	"uterm/internal/update"
	"uterm/internal/window"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Runtime 聚合应用依赖与对外服务。
type Runtime struct {
	App      *application.App
	Store    *store.Store
	Hosts    *host.Service
	Settings *settings.Service
	Terminal *terminal.Service
	SFTP     *sftp.Service
	Snippets *snippet.Service
	Windows  *window.Service
	Agent    *agent.Service
	Update   *update.Service
	Monitor  *monitor.Service
	Docker   *docker.Service
	Manager  *session.Manager
}

// Start 初始化存储、服务并运行桌面应用。
func Start(assets fs.FS) error {
	// 1. 准备数据目录、数据库和加密金库，并把旧 WebView 偏好迁入 SQLite
	// 2. 创建各业务服务并注册到 Wails
	// 3. 打开主窗口并进入事件循环
	dataDir, err := paths.DataDir()
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dataDir, "uterm.db"))
	if err != nil {
		return err
	}
	if err := settings.MigrateLegacyPrefs(st); err != nil {
		_ = st.Close()
		return err
	}
	vault, err := crypto.Open(dataDir)
	if err != nil {
		_ = st.Close()
		return err
	}

	manager := session.NewManager()
	hostSvc := host.NewService(st, vault)
	settingsSvc := settings.NewService(st)
	termSvc := terminal.NewService(st, hostSvc, manager)
	sftpSvc := sftp.NewService(st, manager, termSvc)
	snippetSvc := snippet.NewService(st)
	agentSvc := agent.NewService(st, vault, manager)
	updateSvc := update.NewService()
	monitorSvc := monitor.NewService(st, manager, termSvc)
	dockerSvc := docker.NewService(manager, termSvc)
	winSvc := window.NewService(manager, func() bool {
		values, err := settingsSvc.Get()
		if err != nil {
			return true
		}
		return values.ConfirmClose
	})

	application.RegisterEvent[settings.Values]("settings:changed")
	application.RegisterEvent[session.HostKeyPrompt]("hostkey:prompt")
	application.RegisterEvent[bool]("hosts:changed")
	application.RegisterEvent[string]("window:changed")
	application.RegisterEvent[map[string]string]("session:closed")
	application.RegisterEvent[map[string]any]("sftp:progress")
	application.RegisterEvent[[]sftp.TransferJob]("sftp:transfer")
	application.RegisterEvent[window.DialogResult]("dialog:result")
	application.RegisterEvent[string]("dialog:refresh")
	application.RegisterEvent[string]("panel:show")
	application.RegisterEvent[string]("window:close-request")
	application.RegisterEvent[bool]("snippets:changed")
	application.RegisterEvent[string]("sftp:connect")
	application.RegisterEvent[map[string]any]("files-dropped")
	application.RegisterEvent[agent.Event]("agent:event")
	application.RegisterEvent[bool]("agent:config")

	wailsApp := application.New(application.Options{
		Name:        "UTerm",
		Description: "Cross-platform SSH client",
		Services: []application.Service{
			application.NewService(hostSvc),
			application.NewService(settingsSvc),
			application.NewService(termSvc),
			application.NewService(sftpSvc),
			application.NewService(snippetSvc),
			application.NewService(agentSvc),
			application.NewService(updateSvc),
			application.NewService(monitorSvc),
			application.NewService(dockerSvc),
			application.NewService(winSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	hostSvc.SetApp(wailsApp)
	settingsSvc.SetApp(wailsApp)
	termSvc.SetApp(wailsApp)
	sftpSvc.SetApp(wailsApp)
	snippetSvc.SetApp(wailsApp)
	agentSvc.SetApp(wailsApp)
	winSvc.SetApp(wailsApp)
	monitorSvc.SetApp(wailsApp)
	manager.SetApp(wailsApp)
	manager.SetHostKeyOpen(winSvc.OpenHostKeyDialog)

	wailsApp.HandleStream("terminal", manager.HandleStream)
	winSvc.OpenMain()

	err = wailsApp.Run()
	monitorSvc.Close()
	_ = st.Close()
	if err != nil {
		return fmt.Errorf("应用退出异常: %w", err)
	}
	return nil
}
