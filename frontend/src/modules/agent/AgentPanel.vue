<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { ArrowUp, Bot, Check, ChevronDown, ChevronRight, Copy, Eye, Infinity, ListTodo, Plus, Search, Settings, Square, Terminal, Trash2, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import ContextMenu from "@/components/ContextMenu.vue";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import MarkdownBody from "@/modules/agent/MarkdownBody.vue";
import OsLogo from "@/components/OsLogo.vue";
import { agentApi } from "@/services/api";
import { writeClipboard } from "@/services/clipboard";
import { confirmDialog, openSettingsWindow } from "@/services/dialog";
import { useAgentStore } from "@/stores/agent";
import { getPref, setPref } from "@/services/prefs";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";
import "highlight.js/styles/github.css";

const { t } = useI18n();
const emit = defineEmits(["close"]);
const win = useWindowStore();
const hosts = useHostsStore();
const agent = useAgentStore();
const draft = ref("");
const listEl = ref<HTMLElement | null>(null);
const confirmEl = ref<HTMLElement | null>(null);
const selectMenu = ref<any>(null);
const configured = ref(false);
const modelOptions = ref<any[]>([]);
const currentModelId = ref("");
const busy = ref(false);
const chatId = ref("");
const pendingConfirm = ref<any>(null);
const confirmQueue: any[] = [];
const historyOpen = ref(false);
const sessionId = ref("");
const mode = ref(readMode());
const agentMode = ref(readAgentMode());
const connOpen = ref(false);
const modeOpen = ref(false);
const modelOpen = ref(false);
const agentOpen = ref(false);
const pendingPlan = ref<any>(null);
const modelQuery = ref("");
const provider = ref("");
const openMap = reactive<Record<string, boolean>>({});
let offEvent: (() => void) | null = null;
let offConfig: (() => void) | null = null;
const assistantId = ref("");
const pendingEvents: any[] = [];
const runPhase = ref("");
let eventChain = Promise.resolve();
const stickToBottom = ref(true);
let programmaticScroll = false;

const messages = computed(() => agent.messages);
const canSend = computed(() => Boolean(draft.value.trim()) && !busy.value && configured.value && !pendingConfirm.value && !pendingPlan.value);
const connections = computed(() =>
  win.tabs
    .filter((tab) => tab.kind === "terminal" && tab.session_id && !win.closedSessions[tab.session_id])
    .map((tab, index) => ({
      session_id: tab.session_id,
      host_id: tab.host_id,
      title: tab.title,
      label: `${index + 1}:${tab.title}`,
      os_id: hosts.hosts.find((item) => item.id === tab.host_id)?.os_id || tab.connect_os_id || "",
    })),
);
const selectedConnection = computed(() => connections.value.find((item) => item.session_id === sessionId.value) || null);
const currentMode = computed(() => (sessionId.value ? mode.value : "qa"));
const modeLabel = computed(() => {
  if (currentMode.value === "low") return t("agent.modeLow");
  if (currentMode.value === "medium") return t("agent.modeMedium");
  if (currentMode.value === "high") return t("agent.modeHigh");
  return t("agent.modeQA");
});
const agentModeLabel = computed(() => (agentMode.value === "plan" ? t("agent.modePlan") : t("agent.modeAgent")));
const modeHint = computed(() => {
  if (currentMode.value === "qa") {
    return t("agent.qaHint");
  }
  if (agentMode.value === "plan") {
    return t("agent.planHint");
  }
  return t("agent.agentHint");
});
const currentModel = computed(() => modelOptions.value.find((item: any) => item.id === currentModelId.value) || null);
const currentModelName = computed(() => currentModel.value?.model_name || currentModel.value?.model || t("agent.selectModel"));
const filteredModels = computed(() => {
  const text = modelQuery.value.trim().toLowerCase();
  return modelOptions.value.filter((item: any) => {
    const label = `${item.model_name || ""} ${item.model || ""}`.toLowerCase();
    return !text || label.includes(text);
  });
});
const providerLabel = computed(() => {
  const key = String(provider.value || "").toLowerCase();
  if (key.includes("deepseek")) return "DeepSeek";
  if (key.includes("anthropic")) return "Anthropic";
  if (key.includes("openai")) return "OpenAI";
  return provider.value || t("settings.agent");
});
const chatTitle = computed(() => agent.active?.title || t("agent.newChat"));
const suggestions = computed(() => [t("agent.suggestFix"), t("agent.suggestDisk"), t("agent.suggestPorts")]);
const hasUserMessage = computed(() => messages.value.some((item) => item.role === "user"));
const loadingHint = computed(() => {
  // 1. 确认框或历史页打开时不叠加载提示
  // 2. 命令执行中优先提示正在执行
  // 3. 只有当前助手正在吐正文时才显示正在回复，其余等待一律显示正在思考
  if (!busy.value || pendingConfirm.value || pendingPlan.value || historyOpen.value) {
    return "";
  }
  const running = messages.value.some((item) => item.role === "command" && item.status === "running");
  if (running) {
    return t("agent.runningCommand");
  }
  const current = assistantId.value ? messages.value.find((item) => item.id === assistantId.value) : null;
  if (runPhase.value === "reply" && current?.text) {
    return t("agent.loadingReply");
  }
  return t("agent.thinking");
});

/** 把后端错误码转成可读文案，避免把框架报错直接丢给用户。 */
function errorText(err: any) {
  const text = String(err?.message || err || "").trim();
  if (!text) {
    return t("agent.failed");
  }
  if (text === "max_steps" || text.includes("exceeds max steps")) {
    return t("agent.failed");
  }
  return text;
}

/** 兼容 Wails 事件回调里 data 直接给出或包一层、两层的形态。 */
function eventData(ev: any) {
  let data = ev;
  if (data && typeof data === "object" && "data" in data && (data.name || data.data?.chat_id || data.data?.type)) {
    data = data.data;
  }
  if (data && typeof data === "object" && data.data && (data.data.chat_id || data.data.type) && !data.chat_id && !data.type) {
    data = data.data;
  }
  return data;
}

/** 判断列表是否停在底部附近，用来决定生成时是否继续跟随。 */
function listNearBottom(el: HTMLElement) {
  return el.scrollHeight - el.scrollTop - el.clientHeight <= 48;
}

/** 用户滚离底部后暂停跟随，回到底部再恢复。 */
function onListScroll() {
  const el = listEl.value;
  if (!el || programmaticScroll) {
    return;
  }
  stickToBottom.value = listNearBottom(el);
}

/** 滚轮上滑视为用户主动离开底部，避免生成过程把视图拖回去。 */
function onListWheel(event: WheelEvent) {
  const el = listEl.value;
  if (!el) {
    return;
  }
  if (event.deltaY < 0) {
    stickToBottom.value = false;
    return;
  }
  if (listNearBottom(el)) {
    stickToBottom.value = true;
  }
}

/** 把对话滚到最新一条；用户已离开底部时不抢滚动。 */
async function scrollBottom(force = false) {
  // 1. 等本轮 DOM 更新后再读高度
  // 2. 发送、打开历史等强制贴底；流式输出仅在用户仍停在底部时跟随
  // 3. 标记程序滚动，避免这次改写被当成用户拖动
  await nextTick();
  const el = listEl.value;
  if (!el) {
    return;
  }
  if (!force && !stickToBottom.value) {
    return;
  }
  programmaticScroll = true;
  el.scrollTop = el.scrollHeight;
  stickToBottom.value = true;
  requestAnimationFrame(() => {
    programmaticScroll = false;
  });
}

function historyPayload() {
  return messages.value
    .filter((item) => item.id !== "welcome" && (item.role === "user" || item.role === "assistant" || item.role === "plan") && (item.text || item.thinking))
    .map((item) => ({ role: item.role === "plan" ? "assistant" : item.role, content: item.text || "", reasoning: item.thinking || "" }));
}

function currentAssistant() {
  if (!assistantId.value) {
    assistantId.value = `a-${Date.now()}`;
    messages.value.push({ id: assistantId.value, role: "assistant", text: "" });
  }
  return messages.value.find((item) => item.id === assistantId.value);
}

function parseJSON(text: any) {
  if (text && typeof text === "object") {
    return text;
  }
  try {
    return JSON.parse(String(text || ""));
  } catch {
    return null;
  }
}

/** 从工具参数、确认事件或已保存字段里取出要展示的命令。 */
function commandText(item: any) {
  // 1. 优先用已经解析好的 command 字段
  // 2. 再从 JSON 参数里取 command
  // 3. 参数不完整时尽量抽出 command 字符串
  const direct = String(item?.command || "").trim();
  if (direct) {
    return direct;
  }
  const raw = item?.arguments ?? item?.text ?? "";
  const args = parseJSON(raw);
  const parsed = String(args?.command || "").trim();
  if (parsed) {
    return parsed;
  }
  const matched = String(raw || "").match(/"command"\s*:\s*"((?:\\.|[^"\\])*)"/);
  if (matched?.[1]) {
    try {
      return JSON.parse(`"${matched[1]}"`).trim();
    } catch {
      return matched[1].trim();
    }
  }
  return "";
}

function fillCommand(item: any, command: string) {
  const text = String(command || "").trim();
  if (item && text && !String(item.command || "").trim()) {
    item.command = text;
  }
}

function findCommand(ev: any) {
  if (ev.tool_call_id) {
    const hit = messages.value.find((item) => item.role === "command" && item.call_id === ev.tool_call_id);
    if (hit) {
      return hit;
    }
  }
  return [...messages.value].reverse().find((item) => item.role === "command" && item.status === "running");
}

function shortCommand(command: string) {
  const text = String(command || "").replace(/\s+/g, " ").trim();
  return text.length > 42 ? `${text.slice(0, 42)}…` : text;
}

function commandState(item: any) {
  if (item.status === "running") {
    return "running";
  }
  const result = String(item.result || "");
  if (result.includes("拒绝") || result.toLowerCase().includes("reject")) {
    return "rejected";
  }
  if (result.includes("失败") || result.toLowerCase().includes("fail")) {
    return "failed";
  }
  return "success";
}

function isOpen(id: string, fallback = false) {
  return openMap[id] ?? fallback;
}

function toggleOpen(id: string, fallback = false) {
  openMap[id] = !isOpen(id, fallback);
}

function thinkKey(id: string) {
  return `think-${id}`;
}

/** 当前这条助手消息是否仍在输出思考。 */
function thinkingLive(block: any) {
  return Boolean(busy.value && assistantId.value === block?.id && block?.thinking && runPhase.value !== "reply");
}

/** 思考进行中只取最后几行，避免把面板撑满。 */
function thinkingPreview(text: string) {
  // 1. 去掉末尾空白，避免预览底部多出空行
  // 2. 有换行时只保留最后几行；没有换行时整段交给样式从底部裁切
  const value = String(text || "").replace(/\s+$/g, "");
  const lines = value.split("\n");
  if (lines.length <= 4) {
    return value;
  }
  return lines.slice(-4).join("\n");
}

function thinkExpanded(block: any) {
  return isOpen(thinkKey(block.id), false);
}

function thinkBody(block: any) {
  if (thinkExpanded(block)) {
    return String(block.thinking || "");
  }
  if (thinkingLive(block)) {
    return thinkingPreview(block.thinking);
  }
  return "";
}

/** 把连续命令收成可折叠分组，其余消息按原顺序展示。 */
function transcriptBlocks() {
  // 1. 跳过欢迎语以外的空助手消息和内部工具
  // 2. 连续 command 收成一组
  // 3. 用户和助手消息单独成块
  const source = messages.value.filter((item) => {
    if (item.role === "tool") {
      return false;
    }
    if (item.id === "welcome") {
      return false;
    }
    if (item.role === "assistant" && !item.text && !item.thinking) {
      return false;
    }
    if (item.role === "plan" && !item.text && !(item.steps || []).length) {
      return false;
    }
    return true;
  });
  const blocks: any[] = [];
  let group: any[] = [];
  const flush = () => {
    if (!group.length) {
      return;
    }
    blocks.push({ id: `g-${group[0].id}`, role: "commands", items: group });
    group = [];
  };
  for (const item of source) {
    if (item.role === "command") {
      group.push(item);
      continue;
    }
    flush();
    blocks.push(item);
  }
  flush();
  return blocks;
}

async function handleEvent(raw: any) {
  const ev = eventData(raw) || {};
  if (!chatId.value) {
    if (busy.value) {
      pendingEvents.push(ev);
    }
    return;
  }
  if (ev.chat_id !== chatId.value) {
    return;
  }
  if (ev.type === "reasoning") {
    const item = currentAssistant();
    if (item) {
      item.thinking = `${item.thinking || ""}${ev.reasoning || ev.reasoning_content || ev.text || ""}`;
    }
    runPhase.value = "thinking";
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "text") {
    const item = currentAssistant();
    if (item) {
      item.text = `${item.text || ""}${ev.text || ""}`;
    }
    runPhase.value = "reply";
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "tool_call") {
    assistantId.value = "";
    runPhase.value = "thinking";
    if (ev.tool_name === "get_terminal_context") {
      return;
    }
    if (ev.tool_name === "run_terminal_command") {
      const command = commandText(ev);
      const existing = ev.tool_call_id
        ? messages.value.find((item) => item.role === "command" && item.call_id === ev.tool_call_id)
        : null;
      if (existing) {
        fillCommand(existing, command);
        agent.touch();
        await scrollBottom();
        return;
      }
      const id = `c-${ev.tool_call_id || Date.now()}`;
      messages.value.push({
        id,
        role: "command",
        call_id: ev.tool_call_id || "",
        command,
        arguments: ev.arguments || "",
        status: "running",
      });
      agent.touch();
      await scrollBottom();
      return;
    }
    messages.value.push({
      id: `t-${ev.tool_call_id || Date.now()}`,
      role: "tool",
      call_id: ev.tool_call_id || "",
      name: ev.tool_name || "",
      text: ev.arguments || "",
      status: "running",
    });
    return;
  }
  if (ev.type === "tool_result") {
    if (ev.tool_name === "get_terminal_context") {
      return;
    }
    if (ev.tool_name === "run_terminal_command" || findCommand(ev)) {
      const hit = findCommand(ev);
      if (hit) {
        fillCommand(hit, commandText(ev));
        hit.status = "done";
        hit.result = ev.result || "";
      }
      agent.touch();
      await scrollBottom();
      return;
    }
    const hit = [...messages.value].reverse().find((item) => item.role === "tool" && item.status === "running");
    if (hit) {
      hit.status = "done";
      hit.result = ev.result || "";
    }
    return;
  }
  if (ev.type === "confirm") {
    const command = String(ev.command || "").trim();
    assistantId.value = "";
    runPhase.value = "thinking";
    let hit = findCommand(ev) || [...messages.value].reverse().find((item) => item.role === "command" && item.status === "running");
    if (!hit) {
      hit = {
        id: `c-${ev.tool_call_id || ev.prompt_id || Date.now()}`,
        role: "command",
        call_id: ev.tool_call_id || "",
        command,
        arguments: ev.arguments || "",
        status: "running",
      };
      messages.value.push(hit);
    } else {
      fillCommand(hit, command);
    }
    enqueueConfirm({
      prompt_id: ev.prompt_id,
      command,
    });
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "error") {
    clearConfirms();
    pendingPlan.value = null;
    messages.value.push({ id: `e-${Date.now()}`, role: "assistant", text: errorText(ev.error) });
    busy.value = false;
    chatId.value = "";
    assistantId.value = "";
    runPhase.value = "";
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "plan") {
    const steps = parsePlanSteps(ev.arguments);
    const item = {
      id: `p-${ev.prompt_id || Date.now()}`,
      role: "plan",
      text: ev.text || "",
      steps,
      current: 0,
      prompt_id: ev.prompt_id || "",
    };
    messages.value.push(item);
    pendingPlan.value = ev.prompt_id ? item : null;
    assistantId.value = "";
    runPhase.value = ev.prompt_id ? "thinking" : "";
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "plan_step" || ev.type === "replan") {
    const hit = [...messages.value].reverse().find((item) => item.role === "plan");
    if (hit) {
      hit.steps = parsePlanSteps(ev.arguments) || hit.steps;
      hit.text = ev.type === "replan" ? ev.text || hit.text : hit.text;
      hit.current = Number(ev.command) || hit.current || 0;
    }
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "done") {
    clearConfirms();
    pendingPlan.value = null;
    busy.value = false;
    chatId.value = "";
    assistantId.value = "";
    runPhase.value = "";
    agent.touch();
    void scrollBottom();
  }
}

/** 按到达顺序处理流式事件，避免并发改写同一轮对话状态。 */
function enqueueEvent(raw: any) {
  eventChain = eventChain.then(() => handleEvent(raw)).catch((err: any) => {
    console.error(err?.message || "agent event failed");
  });
  return eventChain;
}

/** 当前没有确认框时立刻展示，否则排到队列里等上一条处理完。 */
function enqueueConfirm(item: any) {
  // 1. 没有 prompt_id 的确认直接丢弃
  // 2. 当前或队列里已有同一条确认时不重复加入
  // 3. 空闲时马上展示，否则进入队列
  if (!item?.prompt_id) {
    return;
  }
  if (pendingConfirm.value?.prompt_id === item.prompt_id) {
    return;
  }
  if (confirmQueue.some((queued) => queued?.prompt_id === item.prompt_id)) {
    return;
  }
  if (!pendingConfirm.value) {
    pendingConfirm.value = item;
    return;
  }
  confirmQueue.push(item);
}

/** 取出下一条待确认命令。 */
function showNextConfirm() {
  pendingConfirm.value = confirmQueue.shift() || null;
}

/** 清空当前确认和排队中的确认。 */
function clearConfirms() {
  pendingConfirm.value = null;
  confirmQueue.length = 0;
}

async function resolveConfirm(accept: boolean) {
  const current = pendingConfirm.value;
  if (!current?.prompt_id) {
    return;
  }
  pendingConfirm.value = null;
  try {
    await agentApi.ResolveTool(current.prompt_id, accept);
    showNextConfirm();
  } catch (err: any) {
    pendingConfirm.value = current;
    win.showToast(err?.message || t("agent.confirmFailed"));
  }
}

function resolveModelId(preferred: string) {
  const models = modelOptions.value;
  if (preferred && models.some((item: any) => item.id === preferred)) {
    return preferred;
  }
  return currentModelId.value && models.some((item: any) => item.id === currentModelId.value)
    ? currentModelId.value
    : models[0]?.id || "";
}

function syncChatModel() {
  const next = resolveModelId(String(agent.active?.model_id || ""));
  currentModelId.value = next;
  if (agent.active && agent.active.model_id !== next) {
    agent.setModel(next);
  }
}

async function loadConfig() {
  try {
    const cfg: any = await agentApi.GetConfig();
    modelOptions.value = Array.isArray(cfg?.models) ? cfg.models.filter((item: any) => item?.id && item?.model) : [];
    provider.value = String(cfg?.provider || "");
    currentModelId.value = String(cfg?.current_model_id || modelOptions.value[0]?.id || "");
    configured.value = Boolean(cfg?.has_api_key && modelOptions.value.length);
    syncChatModel();
  } catch {
    configured.value = false;
    modelOptions.value = [];
  }
}

function onModelChange(value: any) {
  const next = resolveModelId(String(value || ""));
  currentModelId.value = next;
  agent.setModel(next);
}

/** 发送用户消息并开始接收流式回复。 */
async function send(text = draft.value) {
  // 1. 未配置模型时引导去设置
  // 2. 追加用户消息并带上当前会话与历史
  // 3. 启动后端流，后续内容由事件拼接
  await loadConfig();
  if (!configured.value) {
    win.showToast(t("agent.needConfig"));
    return;
  }
  const content = String(text || "").trim();
  if (!content || busy.value) {
    return;
  }
  historyOpen.value = false;
  const boundSession = selectedConnection.value?.session_id || "";
  const history = historyPayload();
  messages.value.push({ id: `u-${Date.now()}`, role: "user", text: content });
  draft.value = "";
  busy.value = true;
  assistantId.value = "";
  runPhase.value = "thinking";
  clearConfirms();
  pendingPlan.value = null;
  pendingEvents.length = 0;
  agent.touch();
  stickToBottom.value = true;
  await scrollBottom(true);
  try {
    chatId.value = await agentApi.ChatStream({
      session_id: boundSession,
      model_id: currentModelId.value,
      mode: boundSession ? mode.value : "qa",
      agent_mode: agentMode.value,
      input: content,
      history,
    });
    const queued = pendingEvents.splice(0, pendingEvents.length);
    for (const item of queued) {
      await enqueueEvent(item);
    }
  } catch (err: any) {
    busy.value = false;
    chatId.value = "";
    runPhase.value = "";
    pendingEvents.length = 0;
    clearConfirms();
    pendingPlan.value = null;
    messages.value.push({ id: `e-${Date.now()}`, role: "assistant", text: errorText(err) });
    agent.touch();
    await scrollBottom(true);
  }
}

async function stop() {
  clearConfirms();
  pendingPlan.value = null;
  if (!chatId.value) {
    return;
  }
  try {
    await agentApi.Stop(chatId.value);
  } catch (err: any) {
    win.showToast(err?.message || t("agent.failed"));
  }
}

function onKey(event: KeyboardEvent) {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    void send();
  }
}

function startNewChat() {
  if (busy.value) {
    return;
  }
  historyOpen.value = false;
  agent.newChat(t("agent.welcome"), currentModelId.value);
}

function openHistoryChat(id: string) {
  if (busy.value) {
    return;
  }
  agent.openChat(id, t("agent.welcome"));
  historyOpen.value = false;
  syncChatModel();
  stickToBottom.value = true;
  void scrollBottom(true);
}

/** 删除历史对话前先确认，避免误点垃圾桶直接清掉记录。 */
async function deleteHistoryChat(item: any) {
  // 1. 没有对话 ID 或正在生成时不处理
  // 2. 弹出确认框，取消则保留原记录
  // 3. 确认后再从历史里移除
  if (!item?.id || busy.value) {
    return;
  }
  const name = String(item.title || t("agent.newChat"));
  if (!(await confirmDialog(t("agent.deleteChat"), t("agent.deleteChatConfirm", { name }), true))) {
    return;
  }
  agent.removeChat(item.id, t("agent.welcome"));
}

function formatTime(value: number) {
  const date = new Date(Number(value) || Date.now());
  return date.toLocaleString();
}

/** 复制对话文本，失败时提示。 */
async function copyText(text: string) {
  const value = String(text || "").trim();
  if (!value) {
    return;
  }
  try {
    await writeClipboard(value);
    win.showToast(t("agent.copied"));
  } catch (err: any) {
    win.showToast(err?.message || t("agent.copyFailed"));
  }
}

/** 判断节点是否落在可复制的对话区域内。 */
function nodeInChat(node: Node | null) {
  if (!node) {
    return false;
  }
  return Boolean(listEl.value?.contains(node) || confirmEl.value?.contains(node));
}

/** 读取对话区当前划选文本；选区不在对话里则返回空。 */
function selectedChatText() {
  // 1. 没有选区或选区已折叠时直接返回
  // 2. 锚点和焦点都要落在对话列表或确认框内，避免误拷终端选区
  // 3. 保留原文换行，只去掉首尾空白
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
    return "";
  }
  if (!nodeInChat(sel.anchorNode) || !nodeInChat(sel.focusNode)) {
    return "";
  }
  return String(sel.toString() || "").replace(/^\s+|\s+$/g, "");
}

/** 把划选文本写入系统剪贴板；快捷键复制不弹成功提示。 */
async function copySelectedChat(notify: boolean) {
  const text = selectedChatText() || String(selectMenu.value?.text || "");
  if (!text) {
    return;
  }
  try {
    await writeClipboard(text);
    if (notify) {
      win.showToast(t("agent.copied"));
    }
  } catch (err: any) {
    win.showToast(err?.message || t("agent.copyFailed"));
  }
}

/** 拦截系统复制，改走 Wails 剪贴板，避开 WebKitGTK 限制。 */
function onChatCopy(event: ClipboardEvent) {
  const text = selectedChatText();
  if (!text) {
    return;
  }
  event.preventDefault();
  event.clipboardData?.setData("text/plain", text);
  void copySelectedChat(false);
}

/** 对话区有划选时，Ctrl/Cmd+C 复制选中文字。 */
function onChatCopyKey(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || event.key.toLowerCase() !== "c") {
    return;
  }
  const target = event.target as HTMLElement | null;
  if (target?.closest?.("textarea, input, [contenteditable='true']")) {
    return;
  }
  if (!selectedChatText()) {
    return;
  }
  event.preventDefault();
  void copySelectedChat(false);
}

/** 划选后右键弹出复制菜单。 */
function onChatMenu(event: MouseEvent) {
  const text = selectedChatText();
  if (!text) {
    return;
  }
  event.preventDefault();
  selectMenu.value = { x: event.clientX, y: event.clientY, text };
}

/** 执行划选复制菜单项。 */
async function onSelectMenu(action: string) {
  const text = String(selectMenu.value?.text || "");
  selectMenu.value = null;
  if (action !== "copy" || !text) {
    return;
  }
  try {
    await writeClipboard(text);
    win.showToast(t("agent.copied"));
  } catch (err: any) {
    win.showToast(err?.message || t("agent.copyFailed"));
  }
}

function onWindowFocus() {
  void loadConfig();
}

/** 读取上次选择的风险模式。 */
function readMode() {
  const raw = String(getPref("uterm.agent.mode") || "qa");
  return raw === "low" || raw === "medium" || raw === "high" ? raw : "qa";
}

/** 读取上次选择的 Plan 或 Agent 模式。 */
function readAgentMode() {
  return String(getPref("uterm.agent.agent_mode") || "") === "plan" ? "plan" : "agent";
}

/** 切换 Plan 或 Agent。 */
function setAgentMode(next: string) {
  agentMode.value = next === "plan" ? "plan" : "agent";
  void setPref("uterm.agent.agent_mode", agentMode.value);
  agentOpen.value = false;
}

/** 解析后端给出的计划步骤。 */
function parsePlanSteps(raw: any) {
  const data = parseJSON(raw);
  const list = Array.isArray(data?.steps) ? data.steps : [];
  return list
    .map((item: any) => ({
      title: String(item?.title || item?.detail || "").trim(),
      detail: String(item?.detail || "").trim(),
    }))
    .filter((item: any) => item.title);
}

/** 确认或取消执行当前计划。 */
async function resolvePlan(accept: boolean) {
  const current = pendingPlan.value;
  if (!current?.prompt_id) {
    return;
  }
  pendingPlan.value = null;
  try {
    await agentApi.ResolveTool(current.prompt_id, accept);
  } catch (err: any) {
    pendingPlan.value = current;
    win.showToast(err?.message || t("agent.confirmFailed"));
  }
}

/** 切换问答或代理风险模式。 */
function setMode(next: string) {
  mode.value = next === "low" || next === "medium" || next === "high" ? next : "qa";
  void setPref("uterm.agent.mode", mode.value);
  modeOpen.value = false;
}

/** 绑定助手要查看的终端；空值表示普通问答。 */
function setSession(next: string) {
  sessionId.value = String(next || "");
  connOpen.value = false;
}

function modelLevel(item: any) {
  const level = String(item?.thinking_level || "");
  return !level || level === "none" ? t("agent.modelStandard") : level;
}

function closeMenus(event?: Event) {
  const target = event?.target as HTMLElement | null;
  if (target?.closest?.(".menu, .chip, .icon-btn, .model-pill, .plus-wrap")) {
    return;
  }
  connOpen.value = false;
  modeOpen.value = false;
  modelOpen.value = false;
  agentOpen.value = false;
  selectMenu.value = null;
}

watch(
  () => win.activeTab?.session_id,
  (id) => {
    if (!sessionId.value && id && !win.closedSessions[id]) {
      sessionId.value = id;
    }
  },
  { immediate: true },
);

watch(connections, (list) => {
  if (sessionId.value && !list.some((item) => item.session_id === sessionId.value)) {
    sessionId.value = "";
  }
});

onMounted(() => {
  agent.ensure(t("agent.welcome"));
  void hosts.load();
  void loadConfig();
  window.addEventListener("pointerdown", closeMenus);
  window.addEventListener("keydown", onChatCopyKey);
  offEvent = Events.On("agent:event", (ev: any) => {
    void enqueueEvent(ev);
  });
  offConfig = Events.On("agent:config", () => {
    void loadConfig();
  });
  window.addEventListener("focus", onWindowFocus);
});

onUnmounted(() => {
  offEvent?.();
  offConfig?.();
  window.removeEventListener("focus", onWindowFocus);
  window.removeEventListener("pointerdown", closeMenus);
  window.removeEventListener("keydown", onChatCopyKey);
});
</script>

<template>
  <!-- AI Agent 面板：对话气泡、可折叠命令记录和区域内确认 -->
  <div class="panel">
    <div class="toolbar">
      <button type="button" class="chat-title" :class="{ active: historyOpen }" @click="historyOpen = !historyOpen">
        <span>{{ chatTitle }}</span>
        <UiIcon :icon="ChevronDown" :size="14" />
      </button>
      <div class="toolbar-actions">
        <button type="button" class="icon-btn" :disabled="busy" :title="t('agent.newChat')" @click="startNewChat">
          <UiIcon :icon="Plus" :size="14" />
        </button>
        <button type="button" class="icon-btn" :title="t('tab.close')" @click="emit('close')">
          <UiIcon :icon="X" :size="14" />
        </button>
      </div>
    </div>
    <p v-if="!configured" class="hint">
      {{ t("agent.needConfig") }}
      <button type="button" class="link" @click="openSettingsWindow">{{ t("agent.openSettings") }}</button>
    </p>
    <div v-if="historyOpen" class="history">
      <p v-if="!agent.historyList.length" class="empty">{{ t("agent.historyEmpty") }}</p>
      <article v-for="item in agent.historyList" :key="item.id" :class="{ active: item.id === agent.activeId }">
        <button type="button" class="history-main" @click="openHistoryChat(item.id)">
          <strong>{{ item.title || t("agent.newChat") }}</strong>
          <span>{{ formatTime(item.updated_at) }}</span>
        </button>
        <button type="button" class="icon-btn" :title="t('agent.deleteChat')" :disabled="busy" @click="deleteHistoryChat(item)">
          <UiIcon :icon="Trash2" :size="14" />
        </button>
      </article>
    </div>
    <div
      v-else
      ref="listEl"
      class="list"
      @scroll="onListScroll"
      @wheel.passive="onListWheel"
      @copy="onChatCopy"
      @contextmenu="onChatMenu"
    >
      <div v-if="!hasUserMessage" class="welcome">
        <div class="welcome-icon">
          <UiIcon :icon="Bot" :size="28" />
        </div>
        <strong>{{ t("agent.askTerminal") }}</strong>
        <p>{{ t("agent.askHint") }}</p>
        <button v-for="item in suggestions" :key="item" type="button" class="suggest" @click="send(item)">
          <span>{{ item }}</span>
          <UiIcon :icon="ChevronRight" :size="14" />
        </button>
      </div>
      <template v-for="block in transcriptBlocks()" :key="block.id">
        <article v-if="block.role === 'user'" class="msg user">
          <p>{{ block.text }}</p>
          <button type="button" class="copy-btn" :title="t('agent.copy')" @click="copyText(block.text)">
            <UiIcon :icon="Copy" :size="13" />
          </button>
        </article>
        <article v-else-if="block.role === 'plan'" class="plan-card">
          <strong>{{ t("agent.planTitle") }}</strong>
          <ol>
            <li v-for="(step, index) in block.steps || []" :key="`${block.id}-${index}`" :class="{ current: Number(block.current) === Number(index) + 1 }">
              <span>{{ step.title }}</span>
              <small v-if="step.detail && step.detail !== step.title">{{ step.detail }}</small>
            </li>
          </ol>
          <div v-if="pendingPlan?.id === block.id" class="confirm-actions">
            <UiButton @click="resolvePlan(false)">{{ t("agent.cancelPlan") }}</UiButton>
            <UiButton variant="primary" @click="resolvePlan(true)">{{ t("agent.executePlan") }}</UiButton>
          </div>
        </article>
        <article v-else-if="block.role === 'commands'" class="cmd-group">
          <button type="button" class="fold" @click="toggleOpen(block.id, false)">
            <UiIcon :icon="isOpen(block.id, false) ? ChevronDown : ChevronRight" :size="14" />
            <span>{{ t("agent.ranCommands", { count: String(block.items.length) }) }}</span>
          </button>
          <div v-if="isOpen(block.id, false)" class="cmd-list">
            <div v-for="item in block.items" :key="item.id" class="cmd-item">
              <button type="button" class="fold cmd-line" @click="toggleOpen(item.id, false)">
                <UiIcon :icon="Terminal" :size="13" />
                <span>{{ t("agent.ranCommand", { command: shortCommand(commandText(item)) }) }}</span>
                <UiIcon :icon="isOpen(item.id, false) ? ChevronDown : ChevronRight" :size="13" />
              </button>
              <div v-if="isOpen(item.id, false)" class="shell">
                <div class="shell-head">
                  <span>Shell</span>
                </div>
                <pre><span class="prompt">$</span> {{ commandText(item) }}<template v-if="item.result">{{ "\n\n" + item.result }}</template></pre>
                <div class="shell-status" :class="commandState(item)">
                  <UiIcon v-if="commandState(item) === 'success'" :icon="Check" :size="13" />
                  <UiIcon v-else-if="commandState(item) !== 'running'" :icon="X" :size="13" />
                  <span>
                    {{
                      commandState(item) === "running"
                        ? t("agent.toolRunning")
                        : commandState(item) === "rejected"
                          ? t("agent.rejected")
                          : commandState(item) === "failed"
                            ? t("agent.commandFailed")
                            : t("agent.success")
                    }}
                  </span>
                </div>
              </div>
            </div>
          </div>
        </article>
        <article v-else class="msg assistant">
          <div v-if="block.thinking" class="think">
            <div class="think-head">
              <button type="button" class="fold" @click="toggleOpen(thinkKey(block.id), false)">
                <UiIcon :icon="thinkExpanded(block) || thinkingLive(block) ? ChevronDown : ChevronRight" :size="14" />
                <span>{{ t("agent.thinkingProcess") }}</span>
              </button>
            </div>
            <pre v-if="thinkBody(block)" class="think-body" :class="{ preview: thinkingLive(block) && !thinkExpanded(block) }"><span>{{ thinkBody(block) }}</span></pre>
          </div>
          <div v-if="block.text" class="answer">
            <div class="md">
              <MarkdownBody :source="block.text" :live="busy && assistantId === block.id" />
            </div>
            <button type="button" class="copy-btn" :title="t('agent.copy')" @click="copyText(block.text)">
              <UiIcon :icon="Copy" :size="13" />
            </button>
          </div>
        </article>
      </template>
      <p v-if="loadingHint" class="loading">
        <span class="spinner" aria-hidden="true" />
        <span>{{ loadingHint }}</span>
      </p>
    </div>
    <div v-if="pendingConfirm" ref="confirmEl" class="confirm" @copy="onChatCopy" @contextmenu="onChatMenu">
      <strong>{{ t("agent.confirmTitle") }}</strong>
      <p>{{ t("agent.confirmCommand") }}</p>
      <pre>{{ pendingConfirm.command }}</pre>
      <div class="confirm-actions">
        <UiButton @click="resolveConfirm(false)">{{ t("agent.confirmReject") }}</UiButton>
        <UiButton variant="danger" @click="resolveConfirm(true)">{{ t("agent.confirmRun") }}</UiButton>
      </div>
    </div>
    <div v-if="!historyOpen" class="composer-wrap">
      <div class="conn-wrap">
        <button type="button" class="chip conn" :disabled="busy" @click.stop="connOpen = !connOpen; modeOpen = false; modelOpen = false; agentOpen = false">
          <UiIcon v-if="!selectedConnection" :icon="Terminal" :size="14" />
          <OsLogo v-else class="conn-logo" :os-id="selectedConnection.os_id" />
          <span>{{ selectedConnection?.label || t("agent.noConnection") }}</span>
          <UiIcon :icon="ChevronDown" :size="13" />
        </button>
        <div v-if="connOpen" class="menu conn-menu" @pointerdown.stop>
          <button type="button" :class="{ active: !sessionId }" @click="setSession('')">
            <UiIcon :icon="Terminal" :size="14" />
            <span>{{ t("agent.noConnection") }}</span>
            <UiIcon v-if="!sessionId" :icon="Check" :size="14" />
          </button>
          <button
            v-for="item in connections"
            :key="item.session_id"
            type="button"
            :class="{ active: item.session_id === sessionId }"
            @click="setSession(item.session_id)"
          >
            <OsLogo class="conn-logo" :os-id="item.os_id" />
            <span>{{ item.label }}</span>
            <UiIcon v-if="item.session_id === sessionId" :icon="Check" :size="14" />
          </button>
        </div>
      </div>
      <p class="mode-hint">{{ modeHint }}</p>
      <textarea
        v-model="draft"
        rows="2"
        wrap="soft"
        :placeholder="t('agent.placeholder')"
        :disabled="busy"
        @keydown="onKey"
      />
      <div class="composer">
        <div class="plus-wrap">
          <button type="button" class="chip" :disabled="busy" :title="agentModeLabel" @click.stop="agentOpen = !agentOpen; modeOpen = false; connOpen = false; modelOpen = false">
            <UiIcon :icon="agentMode === 'plan' ? ListTodo : Infinity" :size="14" />
            <span>{{ agentModeLabel }}</span>
          </button>
          <div v-if="agentOpen" class="menu plus-menu" @pointerdown.stop>
            <button type="button" :class="{ active: agentMode === 'plan' }" @click="setAgentMode('plan')">
              <UiIcon :icon="ListTodo" :size="15" />
              <span>
                <strong>{{ t("agent.modePlan") }}</strong>
                <small>{{ t("agent.modePlanDesc") }}</small>
              </span>
              <UiIcon v-if="agentMode === 'plan'" :icon="Check" :size="14" />
            </button>
            <button type="button" :class="{ active: agentMode === 'agent' }" @click="setAgentMode('agent')">
              <UiIcon :icon="Infinity" :size="15" />
              <span>
                <strong>{{ t("agent.modeAgent") }}</strong>
                <small>{{ t("agent.modeAgentDesc") }}</small>
              </span>
              <UiIcon v-if="agentMode === 'agent'" :icon="Check" :size="14" />
            </button>
          </div>
        </div>
        <div class="mode-wrap">
          <button type="button" class="chip" :disabled="busy || !sessionId" @click.stop="modeOpen = !modeOpen; connOpen = false; modelOpen = false; agentOpen = false">
            <UiIcon :icon="Eye" :size="14" />
            <span>{{ modeLabel }}</span>
          </button>
          <div v-if="modeOpen" class="menu mode-menu" @pointerdown.stop>
            <button type="button" :class="{ active: mode === 'qa' }" @click="setMode('qa')">
              <UiIcon :icon="Eye" :size="15" />
              <span>
                <strong>{{ t("agent.modeQA") }}</strong>
                <small>{{ t("agent.modeQADesc") }}</small>
              </span>
              <UiIcon v-if="mode === 'qa'" :icon="Check" :size="14" />
            </button>
            <button type="button" :class="{ active: mode === 'low' }" @click="setMode('low')">
              <span class="risk low">✓</span>
              <span>
                <strong>{{ t("agent.modeLow") }}</strong>
                <small>{{ t("agent.modeLowDesc") }}</small>
              </span>
              <UiIcon v-if="mode === 'low'" :icon="Check" :size="14" />
            </button>
            <button type="button" :class="{ active: mode === 'medium' }" @click="setMode('medium')">
              <span class="risk medium">⬡</span>
              <span>
                <strong>{{ t("agent.modeMedium") }}</strong>
                <small>{{ t("agent.modeMediumDesc") }}</small>
              </span>
              <UiIcon v-if="mode === 'medium'" :icon="Check" :size="14" />
            </button>
            <button type="button" :class="{ active: mode === 'high' }" @click="setMode('high')">
              <span class="risk high">!</span>
              <span>
                <strong>{{ t("agent.modeHigh") }}</strong>
                <small>{{ t("agent.modeHighDesc") }}</small>
              </span>
              <UiIcon v-if="mode === 'high'" :icon="Check" :size="14" />
            </button>
          </div>
        </div>
        <span class="spacer" />
        <div class="model-wrap">
          <button type="button" class="model-pill" :disabled="busy || !modelOptions.length" @click.stop="modelOpen = !modelOpen; connOpen = false; modeOpen = false; agentOpen = false">
            <span>{{ currentModelName }}</span>
          </button>
          <div v-if="modelOpen" class="menu model-menu" @pointerdown.stop>
            <label class="model-search">
              <UiIcon :icon="Search" :size="14" />
              <input v-model="modelQuery" :placeholder="t('agent.searchModels')" />
            </label>
            <div class="model-group">{{ providerLabel }}</div>
            <button
              v-for="item in filteredModels"
              :key="item.id"
              type="button"
              :class="{ active: item.id === currentModelId }"
              @click="onModelChange(item.id); modelOpen = false"
            >
              <span>{{ item.model_name || item.model }}</span>
              <small>{{ modelLevel(item) }}</small>
              <UiIcon v-if="item.id === currentModelId" :icon="Check" :size="14" />
            </button>
            <button type="button" class="manage" @click="openSettingsWindow(); modelOpen = false">
              <UiIcon :icon="Settings" :size="14" />
              <span>{{ t("agent.manageModels") }}</span>
            </button>
          </div>
        </div>
        <UiButton v-if="busy" icon :title="t('agent.stop')" @click="stop">
          <UiIcon :icon="Square" :size="13" />
        </UiButton>
        <UiButton v-else variant="primary" icon :title="t('agent.send')" :disabled="!canSend" @click="send()">
          <UiIcon :icon="ArrowUp" :size="13" />
        </UiButton>
      </div>
    </div>
    <ContextMenu
      v-if="selectMenu"
      :x="selectMenu.x"
      :y="selectMenu.y"
      :items="[{ id: 'copy', label: t('agent.copy') }]"
      @select="onSelectMenu"
      @close="selectMenu = null"
    />
  </div>
</template>

<style scoped lang="scss">
.panel {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}
.composer-wrap {
  display: grid;
  gap: 8px;
  position: relative;
  font-size: 12px;
}
.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}
.chat-title {
  min-width: 0;
  max-width: calc(100% - 72px);
}
.chat-title {
  font-size: 12px;
}
.chat-title span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.welcome {
  margin: auto 0;
  display: grid;
  justify-items: center;
  gap: 10px;
  padding: 24px 8px 8px;
  text-align: center;
}
.welcome-icon {
  width: 44px;
  height: 44px;
  display: grid;
  place-items: center;
  color: var(--text);
}
.welcome strong {
  font-size: 18px;
}
.welcome p {
  margin: 0 0 8px;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.5;
}
.suggest {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border: 0;
  background: var(--bg-elevated);
  color: var(--text);
  border-radius: 12px;
  padding: 10px 12px;
  text-align: left;
  font-size: 12px;
  line-height: 1.4;
  box-shadow: var(--card-shadow);
}
.suggest:hover {
  background: var(--bg-hover);
}
.conn-wrap,
.mode-wrap,
.model-wrap,
.plus-wrap {
  position: relative;
}
.chip,
.model-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  color: var(--text);
  border-radius: 999px;
  padding: 4px 10px;
  font-size: 12px;
}
.chip > span,
.model-pill span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.conn {
  justify-self: start;
}
.conn-logo {
  width: 18px !important;
  height: 18px !important;
  border-radius: 50% !important;
  flex: 0 0 18px !important;
}
.conn-logo :deep(img) {
  width: 14px;
  height: 14px;
}
.mode-hint {
  margin: 0;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.45;
}
.menu {
  position: absolute;
  z-index: 30;
  min-width: 220px;
  max-width: 320px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
  display: grid;
  gap: 2px;
}
.conn-menu,
.plus-menu,
.mode-menu {
  left: 0;
  bottom: calc(100% + 6px);
}
.plus-menu {
  width: 280px;
}
.plan-card {
  display: grid;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--bg-elevated);
}
.plan-card ol {
  margin: 0;
  padding-left: 18px;
  display: grid;
  gap: 6px;
}
.plan-card li {
  color: var(--text);
  font-size: 12px;
}
.plan-card li.current {
  font-weight: 600;
}
.plan-card small {
  display: block;
  color: var(--text-muted);
  font-size: 11px;
  line-height: 1.4;
}
.conn-menu {
  min-width: 240px;
  width: max-content;
}
.mode-menu {
  width: 280px;
}
.model-menu {
  right: 0;
  bottom: calc(100% + 6px);
  width: 260px;
}
.menu button {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: 100%;
  border: 0;
  background: transparent;
  color: var(--text);
  border-radius: 8px;
  padding: 8px;
  text-align: left;
}
.menu button:hover,
.menu button.active {
  background: var(--bg-hover);
}
/* 只拉长文案列；图标和风险标记也是 span，不能跟着 flex:1 被拉宽 */
.menu button > span:not(.os-logo):not(.risk) {
  min-width: 0;
  flex: 1;
  display: grid;
  gap: 2px;
}
.mode-menu strong {
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
}
.conn-menu button,
.model-menu button {
  align-items: center;
}
.conn-menu button > span:not(.os-logo) {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.menu small {
  color: var(--text-muted);
  font-size: 11px;
  line-height: 1.4;
  white-space: normal;
}
.risk {
  width: 16px;
  flex: 0 0 16px;
  text-align: center;
  font-size: 12px;
  line-height: 18px;
}
.risk.low { color: #1a7f37; }
.risk.medium { color: #6e6e73; }
.risk.high { color: #bf8700; }
.model-search {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--text-muted);
}
.model-search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: none;
  background: transparent;
  font-size: 12px;
}
.model-group {
  padding: 6px 8px 2px;
  color: var(--text-muted);
  font-size: 12px;
}
.manage {
  border-top: 1px solid var(--border) !important;
  border-radius: 0 0 8px 8px !important;
  margin-top: 4px;
}
.spacer {
  flex: 1;
}
.toolbar button,
.icon-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  padding: 4px 6px;
  border-radius: $radius-sm;
}
.toolbar button:hover,
.icon-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.toolbar button.active {
  background: var(--bg-active);
  color: var(--text);
}
.hint {
  margin: 0;
  padding: 6px 8px;
  border-radius: 10px;
  background: var(--bg-muted);
  color: var(--text);
  font-size: 12px;
}
.link {
  border: 0;
  background: transparent;
  color: var(--accent);
  padding: 0;
  text-decoration: underline;
}
.list,
.history {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  overflow-anchor: none;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 2px 12px 8px 2px;
  scrollbar-gutter: stable;
  box-sizing: border-box;
}
.list,
.confirm {
  user-select: text;
  -webkit-user-select: text;
  cursor: text;
}
.list button,
.list .copy-btn,
.list .fold,
.confirm button {
  user-select: none;
  -webkit-user-select: none;
  cursor: pointer;
}
.history article {
  display: flex;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--border);
  border-radius: $radius-sm;
  background: var(--bg);
}
.history article.active {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
  background: var(--bg-active);
}
.history-main {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
  border: 0;
  background: transparent;
  text-align: left;
  padding: 7px 10px;
}
.history-main strong,
.history-main span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history-main strong {
  font-size: 12px;
  font-weight: 600;
}
.history-main span,
.empty,
.loading {
  color: var(--text-muted);
  font-size: 11px;
}
.empty {
  margin: auto;
}
.loading {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
}
.spinner {
  width: 12px;
  height: 12px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.msg.user {
  align-self: flex-end;
  max-width: 86%;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}
.msg.user p {
  margin: 0;
  min-width: 0;
  padding: 10px 12px;
  border-radius: 16px;
  background: var(--bg-muted);
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13px;
  line-height: 1.5;
}
.msg.assistant,
.cmd-group {
  width: 100%;
  min-width: 0;
}
.answer {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}
.answer .md {
  width: 100%;
  min-width: 0;
}
.think-head,
.shell-head {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  min-width: 0;
}
.copy-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  padding: 3px;
  border-radius: $radius-sm;
}
.copy-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.think {
  margin-bottom: 8px;
}
.think-head {
  align-items: center;
}
.think-head .fold {
  flex: 1;
}
.think-body {
  margin: 6px 0 0;
  padding: 8px 10px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
  border-radius: $radius-sm;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.55;
}
.think-body.preview {
  max-height: calc(1.55em * 4 + 16px);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
}
.think-body.preview span {
  display: block;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
}
.md {
  font-size: 13px;
  line-height: 1.6;
  color: var(--text);
  min-width: 0;
}
.fold {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  padding: 2px 0;
  text-align: left;
  font-size: 12px;
}
.fold span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cmd-list {
  display: grid;
  gap: 4px;
  margin: 4px 0 0 6px;
}
.cmd-line {
  color: var(--text-muted);
  padding: 3px 0;
}
.shell {
  margin: 4px 0 6px 18px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--bg-muted);
  overflow: hidden;
}
.shell-head {
  justify-content: space-between;
  align-items: center;
  padding: 10px 12px 0;
  color: var(--text-muted);
  font-size: 12px;
}
.shell pre,
.confirm pre {
  margin: 0;
  padding: 8px 12px 12px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  color: var(--text);
}
.shell .prompt {
  color: var(--text-muted);
}
.shell-status {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  padding: 0 10px 8px;
  font-size: 12px;
  color: var(--text-muted);
}
.shell-status.success {
  color: #1a7f37;
}
.shell-status.failed,
.shell-status.rejected {
  color: var(--danger);
}
.confirm {
  display: grid;
  gap: 8px;
  padding: 10px;
  border: 1px solid color-mix(in srgb, var(--danger) 35%, var(--border));
  border-radius: $radius-sm;
  background: color-mix(in srgb, var(--danger) 8%, var(--bg));
}
.confirm p {
  margin: 0;
  color: var(--text-muted);
  font-size: 12px;
}
.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.md :deep(p) {
  margin: 0 0 10px;
}
.md :deep(p:last-child) {
  margin-bottom: 0;
}
.md :deep(pre) {
  margin: 8px 0;
  padding: 8px;
  overflow: auto;
  border-radius: $radius-sm;
  background: var(--bg-muted);
}
.md :deep(code) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.md :deep(ul),
.md :deep(ol) {
  margin: 0 0 10px;
  padding-left: 18px;
}
.md :deep(.md-table) {
  max-width: 100%;
  margin: 8px 0 10px;
  overflow-x: auto;
}
.md :deep(table) {
  width: max-content;
  min-width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.md :deep(th),
.md :deep(td) {
  border: 1px solid var(--border);
  padding: 5px 8px;
  text-align: left;
  white-space: nowrap;
  vertical-align: top;
}
.md :deep(th) {
  background: var(--bg-muted);
  font-weight: 600;
}
.composer {
  display: flex;
  align-items: center;
  gap: 8px;
}
.composer :deep(.ui-btn.icon) {
  width: 26px;
  height: 26px;
  min-width: 26px;
  min-height: 26px;
  border-radius: 7px;
}
textarea {
  width: 100%;
  min-width: 0;
  resize: none;
  border: 1px solid var(--border);
  background: var(--bg);
  border-radius: $radius-sm;
  padding: 8px 10px;
  outline: none;
  font-size: 13px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
  overflow-x: hidden;
  overflow-y: auto;
}
textarea::placeholder {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
textarea:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
</style>
