<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { Check, ChevronDown, ChevronRight, Copy, History, Plus, Send, Square, Terminal, Trash2, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiSelect from "@/components/UiSelect.vue";
import MarkdownBody from "@/modules/agent/MarkdownBody.vue";
import { agentApi } from "@/services/api";
import { writeClipboard } from "@/services/clipboard";
import { openSettingsWindow } from "@/services/dialog";
import { useAgentStore } from "@/stores/agent";
import { useWindowStore } from "@/stores/window";
import "highlight.js/styles/github.css";

const { t } = useI18n();
const win = useWindowStore();
const agent = useAgentStore();
const draft = ref("");
const listEl = ref<HTMLElement | null>(null);
const configured = ref(false);
const modelOptions = ref<any[]>([]);
const currentModelId = ref("");
const busy = ref(false);
const chatId = ref("");
const pendingConfirm = ref<any>(null);
const confirmQueue: any[] = [];
const historyOpen = ref(false);
const openMap = reactive<Record<string, boolean>>({});
let offEvent: (() => void) | null = null;
let offConfig: (() => void) | null = null;
const assistantId = ref("");
const pendingEvents: any[] = [];
const runPhase = ref("");
let eventChain = Promise.resolve();

const messages = computed(() => agent.messages);
const canSend = computed(() => Boolean(draft.value.trim()) && !busy.value && configured.value && !pendingConfirm.value);
const modelSelectOptions = computed(() =>
  modelOptions.value.map((item: any) => ({
    value: item.id,
    label: item.model_name || item.model || item.id,
  })),
);
const hasUserMessage = computed(() => messages.value.some((item) => item.role === "user"));
const loadingHint = computed(() => {
  // 1. 确认框或历史页打开时不叠加载提示
  // 2. 命令执行中优先提示正在执行
  // 3. 只有当前助手正在吐正文时才显示正在回复，其余等待一律显示正在思考
  if (!busy.value || pendingConfirm.value || historyOpen.value) {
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

/** 把对话滚到最新一条。 */
async function scrollBottom() {
  await nextTick();
  const el = listEl.value;
  if (!el) {
    return;
  }
  el.scrollTop = el.scrollHeight;
}

function historyPayload() {
  return messages.value
    .filter((item) => item.id !== "welcome" && (item.role === "user" || item.role === "assistant") && (item.text || item.thinking))
    .map((item) => ({ role: item.role, content: item.text || "", reasoning: item.thinking || "" }));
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
    if (item.id === "welcome" && hasUserMessage.value) {
      return false;
    }
    if (item.role === "assistant" && !item.text && !item.thinking) {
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
    messages.value.push({ id: `e-${Date.now()}`, role: "assistant", text: errorText(ev.error) });
    busy.value = false;
    chatId.value = "";
    assistantId.value = "";
    runPhase.value = "";
    agent.touch();
    void scrollBottom();
    return;
  }
  if (ev.type === "done") {
    clearConfirms();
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
  const tab = win.activeTab;
  const sessionId = tab?.kind === "terminal" && tab.session_id && !win.closedSessions[tab.session_id] ? tab.session_id : "";
  const history = historyPayload();
  messages.value.push({ id: `u-${Date.now()}`, role: "user", text: content });
  draft.value = "";
  busy.value = true;
  assistantId.value = "";
  runPhase.value = "thinking";
  clearConfirms();
  pendingEvents.length = 0;
  agent.touch();
  await scrollBottom();
  try {
    chatId.value = await agentApi.ChatStream({
      session_id: sessionId,
      model_id: currentModelId.value,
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
    messages.value.push({ id: `e-${Date.now()}`, role: "assistant", text: errorText(err) });
    agent.touch();
    await scrollBottom();
  }
}

async function stop() {
  clearConfirms();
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
  void scrollBottom();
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

function onWindowFocus() {
  void loadConfig();
}

onMounted(() => {
  agent.ensure(t("agent.welcome"));
  void loadConfig();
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
});
</script>

<template>
  <!-- AI Agent 面板：对话气泡、可折叠命令记录和区域内确认 -->
  <div class="panel">
    <div class="toolbar">
      <button type="button" :class="{ active: historyOpen }" @click="historyOpen = !historyOpen">
        <UiIcon :icon="History" :size="14" />
        {{ t("agent.history") }}
      </button>
      <button type="button" :disabled="busy" @click="startNewChat">
        <UiIcon :icon="Plus" :size="14" />
        {{ t("agent.newChat") }}
      </button>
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
        <button type="button" class="icon-btn" :title="t('agent.deleteChat')" :disabled="busy" @click="agent.removeChat(item.id, t('agent.welcome'))">
          <UiIcon :icon="Trash2" :size="14" />
        </button>
      </article>
    </div>
    <div v-else ref="listEl" class="list">
      <template v-for="block in transcriptBlocks()" :key="block.id">
        <article v-if="block.role === 'user'" class="msg user">
          <p>{{ block.text }}</p>
          <button type="button" class="copy-btn" :title="t('agent.copy')" @click="copyText(block.text)">
            <UiIcon :icon="Copy" :size="13" />
          </button>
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
    <div v-if="pendingConfirm" class="confirm">
      <strong>{{ t("agent.confirmTitle") }}</strong>
      <p>{{ t("agent.confirmCommand") }}</p>
      <pre>{{ pendingConfirm.command }}</pre>
      <div class="confirm-actions">
        <UiButton @click="resolveConfirm(false)">{{ t("agent.confirmReject") }}</UiButton>
        <UiButton variant="danger" @click="resolveConfirm(true)">{{ t("agent.confirmRun") }}</UiButton>
      </div>
    </div>
    <div v-if="!historyOpen" class="composer-wrap">
      <!-- 模型选择放在输入框上方，保持紧凑 -->
      <UiSelect
        v-if="modelSelectOptions.length"
        class="model-pick"
        :model-value="currentModelId"
        :options="modelSelectOptions"
        :placeholder="t('agent.selectModel')"
        :disabled="busy"
        @update:model-value="onModelChange"
      />
      <div class="composer">
        <textarea
          v-model="draft"
          rows="3"
          wrap="soft"
          :placeholder="t('agent.placeholder')"
          :disabled="busy"
          @keydown="onKey"
        />
        <UiButton v-if="busy" icon :title="t('agent.stop')" @click="stop">
          <UiIcon :icon="Square" :size="15" />
        </UiButton>
        <UiButton v-else variant="primary" icon :title="t('agent.send')" :disabled="!canSend" @click="send()">
          <UiIcon :icon="Send" :size="15" />
        </UiButton>
      </div>
    </div>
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
  gap: 6px;
}
.model-pick {
  justify-self: start;
  width: max-content;
  min-width: 188px;
  max-width: 100%;
}
.model-pick :deep(.ui-select-trigger) {
  width: 100%;
  min-height: 24px;
  padding: 2px 8px;
  font-size: 12px;
  gap: 4px;
  white-space: nowrap;
}
.model-pick :deep(.ui-select-trigger span),
.model-pick :deep(.ui-select-menu li span) {
  white-space: nowrap;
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
  color: var(--accent);
}
.hint {
  margin: 0;
  padding: 6px 8px;
  border-radius: $radius-sm;
  background: var(--bg-active);
  color: var(--accent);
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
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 2px 12px 8px 2px;
  scrollbar-gutter: stable;
  box-sizing: border-box;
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
  padding: 8px 10px;
}
.history-main strong,
.history-main span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history-main span,
.empty,
.loading {
  color: var(--text-muted);
  font-size: 12px;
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
  align-items: flex-end;
  gap: 8px;
}
textarea {
  flex: 1;
  min-width: 0;
  resize: none;
  border: 1px solid var(--border);
  background: var(--bg);
  border-radius: $radius-sm;
  padding: 8px 10px;
  outline: none;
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
