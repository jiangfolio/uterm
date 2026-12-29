//go:build unix

package terminal

import "strings"

// withTerminalEnv 写入终端能力环境变量，让 shell 和彩色工具输出 ANSI 高亮。
func withTerminalEnv(base []string) []string {
	// 1. 覆盖 TERM / COLORTERM / CLICOLOR，避免 GUI 启动时继承 dumb 或无色环境
	// 2. 其余原有变量原样保留
	overrides := map[string]string{
		"TERM":      "xterm-256color",
		"COLORTERM": "truecolor",
		"CLICOLOR":  "1",
	}
	out := make([]string, 0, len(base)+len(overrides))
	seen := map[string]bool{}
	for _, item := range base {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			out = append(out, item)
			continue
		}
		if value, hit := overrides[key]; hit {
			if seen[key] {
				continue
			}
			out = append(out, key+"="+value)
			seen[key] = true
			continue
		}
		out = append(out, item)
	}
	for key, value := range overrides {
		if !seen[key] {
			out = append(out, key+"="+value)
		}
	}
	return out
}
