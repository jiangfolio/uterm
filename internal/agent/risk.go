package agent

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	modeQA     = "qa"
	modeLow    = "low"
	modeMedium = "medium"
	modeHigh   = "high"

	agentModePlan  = "plan"
	agentModeReact = "agent"
)

type commandRisk int

const (
	riskRead commandRisk = iota
	riskChange
	riskDanger
	riskExtreme
)

var (
	spaceSplit   = regexp.MustCompile(`\s+`)
	segmentSplit = regexp.MustCompile(`\s*(?:&&|\|\||[;|\n])\s*`)
)

var readCommands = map[string]struct{}{
	"ls": {}, "ll": {}, "la": {}, "cat": {}, "head": {}, "tail": {}, "less": {}, "more": {},
	"pwd": {}, "whoami": {}, "id": {}, "uname": {}, "hostname": {}, "date": {}, "uptime": {},
	"df": {}, "du": {}, "free": {}, "ps": {}, "top": {}, "htop": {}, "ss": {}, "netstat": {},
	"lsof": {}, "ip": {}, "ifconfig": {}, "ping": {}, "traceroute": {}, "tracepath": {},
	"dig": {}, "nslookup": {}, "host": {}, "git": {}, "find": {}, "grep": {}, "egrep": {},
	"fgrep": {}, "rg": {}, "awk": {}, "sed": {}, "wc": {}, "stat": {}, "file": {}, "which": {},
	"type": {}, "command": {}, "env": {}, "printenv": {}, "echo": {}, "printf": {},
	"journalctl": {}, "dmesg": {}, "lsblk": {}, "lscpu": {}, "lspci": {}, "lsmod": {},
	"timedatectl": {}, "locale": {}, "history": {}, "man": {}, "help": {}, "tree": {},
	"realpath": {}, "readlink": {}, "basename": {}, "dirname": {}, "sort": {}, "uniq": {},
	"cut": {}, "tr": {}, "column": {}, "jq": {}, "yq": {}, "curl": {}, "wget": {},
	"docker": {}, "kubectl": {}, "systemctl": {}, "service": {}, "true": {}, "false": {},
	"test": {}, "[": {}, "cmp": {}, "diff": {}, "md5sum": {}, "sha256sum": {}, "nproc": {},
	"arch": {}, "groups": {}, "w": {}, "who": {}, "last": {}, "vmstat": {},
	"iostat": {}, "pidof": {}, "pgrep": {},
}

var changeCommands = map[string]struct{}{
	"mkdir": {}, "touch": {}, "cp": {}, "ln": {}, "chmod": {}, "tee": {},
}

var defaultDangerNames = []string{
	"rm", "rmdir", "mv", "dd", "chown", "chgrp", "chmod", "kill",
	"killall", "pkill", "useradd", "userdel", "usermod", "passwd",
	"groupadd", "visudo", "crontab", "iptables", "ufw", "firewall-cmd",
	"mount", "umount", "mkfs", "fdisk", "parted", "apt", "apt-get",
	"yum", "dnf", "pacman", "zypper", "pip", "pip3", "npm",
	"yarn", "pnpm", "helm", "terraform", "ansible", "sudo", "su",
	"truncate", "shred", "unlink", "reboot", "shutdown",
	"find * -delete", "find * -exec *", "find * -execdir *",
	"docker rm *", "docker rmi *", "docker stop *", "docker kill *", "docker prune *",
	"kubectl delete *", "kubectl drain *",
	"systemctl stop *", "systemctl restart *", "systemctl disable *", "systemctl mask *", "systemctl kill *",
	"service * stop", "git push *", "git reset *",
}

var defaultExtremeRules = []string{
	"rm -rf /",
	"rm -rf /*",
	"rm -rf ~",
	"rm -rf $HOME",
	"mkfs",
	"dd of=/dev/",
	":(){ :|:& };:",
	">/dev/sd",
	">/dev/nvme",
	"shutdown",
	"reboot",
	"halt",
	"poweroff",
	"init 0",
	"init 6",
	"curl * | sh",
	"curl * | bash",
	"wget * | sh",
	"wget * | bash",
	"chmod -R 777 /",
	"iptables -F",
	"wipefs",
}

// commandPolicy 当前生效的危险命令和极高风险规则。
type commandPolicy struct {
	dangerNames  map[string]struct{}
	dangerRules  []string
	extremeRules []string
}

/** 默认危险命令名单。 */
func defaultDangerCommands() []string {
	return append([]string{}, defaultDangerNames...)
}

/** 默认极高风险规则。 */
func defaultExtremeCommands() []string {
	return append([]string{}, defaultExtremeRules...)
}

/** 配置缺失时回落到默认名单；显式空列表保持为空。 */
func filledCommandRules(items, fallback []string) []string {
	if items == nil {
		return append([]string{}, fallback...)
	}
	return append([]string{}, items...)
}

/** 整理命令规则：去空白、去重，并限制条数和长度。 */
func normalizeCommandRules(items, fallback []string) ([]string, error) {
	// 1. 未传名单时沿用默认规则
	// 2. 丢掉空行并按小写去重
	// 3. 超出条数或单条过长则拒绝
	if items == nil {
		return append([]string{}, fallback...), nil
	}
	if len(items) > maxCommandRules {
		return nil, fmt.Errorf("危险命令数量超出上限")
	}
	out := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		text := strings.TrimSpace(item)
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > maxCommandRuleLen {
			return nil, fmt.Errorf("危险命令过长")
		}
		key := strings.ToLower(text)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, text)
	}
	return out, nil
}

func defaultCommandPolicy() commandPolicy {
	return policyFromRules(defaultDangerCommands(), defaultExtremeCommands())
}

func policyFromConfig(cfg storedConfig) commandPolicy {
	return policyFromRules(
		filledCommandRules(cfg.DangerCommands, defaultDangerCommands()),
		filledCommandRules(cfg.ExtremeCommands, defaultExtremeCommands()),
	)
}

func policyFromRules(danger, extreme []string) commandPolicy {
	policy := commandPolicy{
		dangerNames:  map[string]struct{}{},
		dangerRules:  []string{},
		extremeRules: append([]string{}, extreme...),
	}
	for _, item := range danger {
		text := strings.TrimSpace(item)
		if text == "" {
			continue
		}
		if !strings.ContainsAny(text, " \t") {
			policy.dangerNames[strings.ToLower(text)] = struct{}{}
			continue
		}
		policy.dangerRules = append(policy.dangerRules, text)
	}
	return policy
}

func (p commandPolicy) matchesExtreme(command string) bool {
	return matchAnyRule(command, p.extremeRules)
}

func (p commandPolicy) matchesDanger(command, name string) bool {
	if _, ok := p.dangerNames[strings.ToLower(name)]; ok {
		return true
	}
	return matchAnyRule(command, p.dangerRules)
}

func matchAnyRule(command string, rules []string) bool {
	for _, rule := range rules {
		if ruleMatches(command, rule) {
			return true
		}
	}
	return false
}

/** 单词语规则匹配命令名；带空格或符号的规则按短语边界匹配。 */
func ruleMatches(command, rule string) bool {
	text := strings.ToLower(strings.TrimSpace(command))
	pattern := strings.ToLower(strings.TrimSpace(rule))
	if text == "" || pattern == "" {
		return false
	}
	if hasWildcardToken(pattern) {
		return wildcardMatch(text, pattern)
	}
	if !strings.ContainsAny(pattern, " \t|>") && !strings.Contains(pattern, "/") {
		for _, part := range segmentSplit.Split(text, -1) {
			fields := commandFields(part)
			if len(fields) > 0 && commandName(fields[0]) == pattern {
				return true
			}
		}
		return false
	}
	return phraseMatch(text, pattern)
}

/** 只有单独的 * 才表示任意文本，避免把 rm -rf /* 里的 * 当成通配。 */
func hasWildcardToken(pattern string) bool {
	for _, field := range strings.Fields(pattern) {
		if field == "*" {
			return true
		}
	}
	return false
}

/** 把设置里的 * 当成任意文本，用来配置管道下载执行这类命令。 */
func wildcardMatch(text, pattern string) bool {
	parts := strings.Split(pattern, "*")
	for i, part := range parts {
		parts[i] = regexp.QuoteMeta(part)
	}
	matched, err := regexp.MatchString("(?i)"+strings.Join(parts, ".*"), text)
	return err == nil && matched
}

func phraseMatch(text, pattern string) bool {
	start := 0
	for {
		idx := strings.Index(text[start:], pattern)
		if idx < 0 {
			return false
		}
		idx += start
		end := idx + len(pattern)
		beforeOK := idx == 0 || text[idx-1] == ' ' || text[idx-1] == '\t'
		afterOK := end == len(text) || text[end] == ' ' || text[end] == '\t'
		// /dev/ 这类前缀允许后面继续跟设备名；单独的根路径 / 不能匹配 /tmp
		if !afterOK && strings.HasSuffix(pattern, "/") && !strings.HasSuffix(pattern, " /") && pattern != "/" {
			afterOK = true
		}
		if beforeOK && afterOK {
			return true
		}
		start = idx + 1
	}
}

/** 把前端传来的风险模式收成受支持的取值。 */
func normalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case modeLow, modeMedium, modeHigh:
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return modeQA
	}
}

/** 把前端传来的代理模式收成 Plan 或 Agent。 */
func normalizeAgentMode(mode string) string {
	if strings.ToLower(strings.TrimSpace(mode)) == agentModePlan {
		return agentModePlan
	}
	return agentModeReact
}

/** 判断当前风险模式是否允许执行终端命令。 */
func modeAllowsCommand(mode string) bool {
	return normalizeMode(mode) != modeQA
}

/** 按风险模式决定这条命令是否必须先让用户确认。 */
func commandNeedsConfirm(mode, command string, policy commandPolicy) bool {
	// 1. 问答模式一律不自动执行
	// 2. 低风险只放行只读检查
	// 3. 中风险再放行小范围改动，高风险只拦住配置中的极高风险命令
	mode = normalizeMode(mode)
	if mode == modeQA {
		return true
	}
	risk := classifyCommand(command, policy)
	switch mode {
	case modeLow:
		return risk != riskRead
	case modeMedium:
		return risk >= riskDanger
	case modeHigh:
		return risk >= riskExtreme
	default:
		return true
	}
}

/** 评估整条命令的风险，取各段里最高的一级。 */
func classifyCommand(command string, policy commandPolicy) commandRisk {
	// 1. 先看整句是否命中配置中的极高风险规则
	// 2. 再按管道、与或、分号拆段，逐段评级
	// 3. 任一段更高就抬高整句风险
	text := strings.TrimSpace(command)
	if text == "" {
		return riskDanger
	}
	if policy.matchesExtreme(text) {
		return riskExtreme
	}
	highest := riskRead
	for _, part := range segmentSplit.Split(text, -1) {
		risk := classifySegment(part, policy)
		if risk > highest {
			highest = risk
		}
	}
	return highest
}

/** 评估单段命令的风险。 */
func classifySegment(segment string, policy commandPolicy) commandRisk {
	text := strings.TrimSpace(segment)
	if text == "" {
		return riskRead
	}
	if policy.matchesExtreme(text) {
		return riskExtreme
	}
	fields := commandFields(text)
	if len(fields) == 0 {
		return riskDanger
	}
	name := commandName(fields[0])
	args := fields[1:]
	if policy.matchesDanger(text, name) {
		return riskDanger
	}
	if name == "sudo" || name == "su" {
		return classifySegment(strings.Join(args, " "), policy)
	}
	if writesOutput(text) && name != "echo" && name != "printf" {
		if _, ok := readCommands[name]; ok {
			return riskChange
		}
	}
	if name == "sed" && hasFlagPrefix(args, "-i") {
		return riskChange
	}
	if name == "git" {
		return classifyGit(args)
	}
	if name == "docker" {
		return classifyPrefixed(args, []string{"ps", "images", "logs", "inspect", "stats", "info", "version"})
	}
	if name == "kubectl" {
		return classifyPrefixed(args, []string{"get", "describe", "logs", "top", "explain", "api-resources", "version"})
	}
	if name == "systemctl" || name == "service" {
		return classifyPrefixed(args, []string{"status", "is-active", "is-enabled", "show", "list-units", "list-unit-files"})
	}
	if name == "curl" || name == "wget" {
		if hasArg(args, "-o") || hasArg(args, "-O") || hasArg(args, "--output") {
			return riskChange
		}
		return riskRead
	}
	if _, ok := readCommands[name]; ok {
		if writesOutput(text) {
			return riskChange
		}
		return riskRead
	}
	if _, ok := changeCommands[name]; ok {
		return riskChange
	}
	// 未列入设置的命令不当成危险命令，只按普通改动处理
	return riskChange
}

func classifyGit(args []string) commandRisk {
	if len(args) == 0 {
		return riskRead
	}
	switch args[0] {
	case "status", "log", "diff", "show", "branch", "remote", "rev-parse", "describe", "blame":
		return riskRead
	case "add", "commit", "stash", "checkout", "switch", "restore", "pull", "fetch", "merge":
		return riskChange
	default:
		return riskChange
	}
}

func classifyPrefixed(args []string, reads []string) commandRisk {
	if len(args) == 0 {
		return riskRead
	}
	head := args[0]
	for _, item := range reads {
		if head == item {
			return riskRead
		}
	}
	return riskChange
}

func commandFields(text string) []string {
	cleaned := strings.TrimSpace(text)
	for strings.Contains(cleaned, "=") {
		fields := spaceSplit.Split(cleaned, 2)
		if len(fields) == 0 || !strings.Contains(fields[0], "=") || strings.HasPrefix(fields[0], "-") {
			break
		}
		if len(fields) == 1 {
			return nil
		}
		cleaned = strings.TrimSpace(fields[1])
	}
	if cleaned == "" {
		return nil
	}
	return spaceSplit.Split(cleaned, -1)
}

func commandName(token string) string {
	name := strings.TrimSpace(token)
	if idx := strings.LastIndex(name, "/"); idx >= 0 && idx < len(name)-1 {
		name = name[idx+1:]
	}
	return name
}

func writesOutput(text string) bool {
	cleaned := strings.ReplaceAll(text, ">/dev/null", "")
	cleaned = strings.ReplaceAll(cleaned, "2>/dev/null", "")
	cleaned = strings.ReplaceAll(cleaned, "&>/dev/null", "")
	return strings.Contains(cleaned, ">")
}

func hasArg(args []string, want string) bool {
	for _, item := range args {
		if item == want {
			return true
		}
	}
	return false
}

func hasFlagPrefix(args []string, prefix string) bool {
	for _, item := range args {
		if strings.HasPrefix(item, prefix) {
			return true
		}
	}
	return false
}

/** 按风险模式生成系统提示词，说明能不能看终端、能不能执行命令。 */
func promptForMode(mode string) string {
	base := `You are UTerm's terminal assistant. Help the user operate the selected SSH or local terminal.
Call get_terminal_context once at the start of a task, then reuse that result. The context includes recent on-screen terminal output.
Keep investigating until you can answer; when evidence is enough, stop calling tools and summarize.
Explain results clearly. If there is no active terminal, say so instead of inventing output.`
	switch normalizeMode(mode) {
	case modeLow:
		return base + "\nYou are in low-risk agent mode. Read-only inspection commands may run automatically. Any command that changes the system must be confirmed by the user."
	case modeMedium:
		return base + "\nYou are in medium-risk agent mode. Read-only checks and small-scope changes may run automatically. Deletes, permission changes, package installs, service stops and other higher-impact commands must be confirmed by the user."
	case modeHigh:
		return base + "\nYou are in high-risk agent mode. Most commands may run automatically. Extreme-risk commands such as recursive root deletes, disk writes, reboot and remote pipe-to-shell still require user confirmation."
	default:
		return base + "\nYou are in question-answer mode. Do not call run_terminal_command. Only analyze the terminal context and answer. If a command is required, tell the user to switch to a risk mode that can run commands."
	}
}

/** Planner 提示词：只根据目标和终端上下文写出分步计划，不执行命令。 */
func promptForPlanner() string {
	return `You are UTerm's planner. Read the user goal and the terminal context, then write an executable plan.
Do not run commands and do not change the system.
Reply with JSON only, no markdown fence:
{"steps":[{"title":"short step title","detail":"what to do and how to judge success"}]}
Use 2 to 8 steps. Write titles and details in the user's language.`
}

/** 单步执行提示词：只完成当前计划步骤。 */
func promptForPlanStep(risk, goal, title, detail string, index, total int) string {
	return promptForMode(risk) + fmt.Sprintf(`
You are executing a Plan-and-Execute workflow.
User goal: %s
Current step %d/%d: %s
Step detail: %s
Only complete this step. Then report the result clearly. Do not start later steps.`, goal, index, total, title, detail)
}

/** 重规划提示词：根据已完成步骤的结果改写剩余步骤。 */
func promptForReplan() string {
	return `You are UTerm's replanner. A plan step failed or diverged.
Reply with JSON only, no markdown fence:
{"steps":[{"title":"short step title","detail":"what to do and how to judge success"}]}
Return only the remaining steps. If the goal is already done or cannot continue, return {"steps":[]}.
Write titles and details in the user's language.`
}

/** 计划执行结束后的汇总提示词。 */
func promptForPlanSummary() string {
	return `Summarize the Plan-and-Execute run for the user. Use the goal, plan steps and step results.
Do not call tools. Reply in the user's language with a normal final answer.`
}
