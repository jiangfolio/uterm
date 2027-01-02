// Package components 存放应用自定义的 Viva 页面组件。
package components

import "github.com/vivaui/viva/ui"

const (
	// TitlebarHeight 是独立窗口自定义标题栏高度，与 Motty 独立窗口条带一致。
	TitlebarHeight  = float32(28)
	titlebarTextPad = float32(16) // 标题文字与窗口边缘、窗口按钮之间的空隙
)

// Titlebar 声明可拖动窗口的自定义标题栏：左侧标题文字，整条可拖动。
func Titlebar(title string) ui.Box {
	// 1. 读取主题与 Viva 绘制的窗口按钮占用的左右内边距
	// 2. 声明定高标题栏，整条可拖动，标题过长时省略
	theme := ui.PageTheme()
	leading, trailing := ui.TitlebarInsets()
	return ui.Row().Height(TitlebarHeight-1).Shrink(0).Background(theme.Background).
		PadSides(0, trailing+titlebarTextPad, 0, leading+titlebarTextPad).
		Items(ui.Center).MovesWindow().Children(func() {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(ui.WeightMedium).
			Color(theme.Foreground).Ellipsis().Shrink(1)
	})
}
