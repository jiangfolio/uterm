<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { BotMessageSquare, FileCode, FlaskConical, Palette, Plug, Search, Terminal, Trash2 } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import { hidePanelWindow, onPanelShow, revealCurrentWindow } from "@/services/panel";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import UiSegmented from "@/components/UiSegmented.vue";
import UiSelect from "@/components/UiSelect.vue";
import UiSwitch from "@/components/UiSwitch.vue";
import { agentApi } from "@/services/api";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const win = useWindowStore();
const { t } = useI18n();
const panelWindow = new URLSearchParams(window.location.search).get("panel") === "settings";
let settled = false;
const form = reactive({ ...settings.values });
const original = { ...settings.values };
const section = reactive({ current: "appearance" });
const query = ref("");
const agentForm = reactive({
  preset: "openai",
  provider: "openai",
  base_url: "",
  api_key: "",
  models: [] as any[],
  current_model_id: "",
  has_api_key: false,
  mcp_servers: [] as any[],
  danger_commands_text: "",
  extreme_commands_text: "",
});
const agentHint = ref("");
const agentBusy = ref(false);
const modelOptions = ref<any[]>([]);
const maxModels = 32;
let agentSnapshot: any = null;
const languageOptions = computed(() => [
  { value: "auto", label: t("settings.languageAuto") },
  { value: "zh-CN", label: t("settings.languageZh") },
  { value: "en", label: t("settings.languageEn") },
]);
const editorThemeOptions = computed(() => [
  { value: "auto", label: t("settings.themeAuto") },
  { value: "light", label: t("settings.themeLight") },
  { value: "dark", label: t("settings.themeDark") },
]);
const navItems = computed(() => [
  { id: "appearance", label: t("settings.appearance"), icon: Palette },
  { id: "terminal", label: t("settings.terminal"), icon: Terminal },
  { id: "editor", label: t("settings.editor"), icon: FileCode },
  { id: "agent", label: t("settings.agent"), icon: BotMessageSquare },
  { id: "mcp", label: t("settings.agentMcp"), icon: Plug },
]);
const visibleNav = computed(() => {
  const keyword = String(query.value || "").trim().toLowerCase();
  if (!keyword) {
    return navItems.value;
  }
  return navItems.value.filter((item) => item.label.toLowerCase().includes(keyword));
});
const sectionTitle = computed(() => {
  const current = navItems.value.find((item) => item.id === section.current);
  return current?.label || t("settings.title");
});
const presetOptions = computed(() => [
  { value: "openai", label: t("settings.agentPresetOpenAI") },
  { value: "anthropic", label: t("settings.agentPresetAnthropic") },
  { value: "deepseek", label: t("settings.agentPresetDeepSeek") },
  { value: "deepseek-anthropic", label: t("settings.agentPresetDeepSeekAnthropic") },
  { value: "custom", label: t("settings.agentPresetCustom") },
]);

async function hydrate() {
  // 1. 主窗口页只拉配置；独立窗口还要补平台信息
  // 2. 同步表单
  // 3. 单独加载 Agent 配置，密钥不回填明文
  if (panelWindow) {
    await Promise.all([settings.load(), win.bootstrapPanel(), loadAgent()]);
  } else {
    await Promise.all([settings.load(), loadAgent()]);
  }
  Object.assign(form, settings.values);
  Object.assign(original, settings.values);
}

/** 关闭设置：独立窗口隐藏，主窗口页则关掉对应标签。 */
async function closePage() {
  if (panelWindow) {
    void hidePanelWindow();
    return;
  }
  const tab = win.tabs.find((item) => item.kind === "settings");
  if (tab) {
    await win.closeTab(tab.id);
  }
}

let offShow: (() => void) | null = null;

onMounted(async () => {
  await hydrate();
  if (panelWindow) {
    await revealCurrentWindow();
    offShow = onPanelShow((name) => {
      if (!name || name === "settings") {
        void hydrate();
      }
    });
  }
});

onUnmounted(() => {
  offShow?.();
  // 未保存就离开时撤回外观预览，避免语言和字号停在半成品状态
  if (!settled) {
    settings.preview(original);
  }
});

watch(visibleNav, (items) => {
  // 搜索后若当前分类被滤掉，切到第一条匹配项
  if (!items.length) {
    return;
  }
  if (!items.some((item) => item.id === section.current)) {
    section.current = items[0].id;
  }
});

watch(
  () => [form.language, form.terminal_font_size, form.terminal_font],
  () => {
    const size = Number(form.terminal_font_size);
    settings.preview({
      theme: "light",
      language: form.language,
      terminal_font_size:
        Number.isFinite(size) && size >= 10 && size <= 28 ? Math.round(size) : settings.values.terminal_font_size,
      terminal_font: form.terminal_font,
    });
  },
);

function emptyMcp() {
  return {
    name: "",
    enabled: true,
    transport: "stdio",
    command: "",
    args_text: "",
    env_text: "",
    url: "",
  };
}

function parseArgs(text: string) {
  return String(text || "")
    .split(/\s+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

function parseEnv(text: string) {
  const env: Record<string, string> = {};
  String(text || "")
    .split("\n")
    .forEach((line) => {
      const trimmed = line.trim();
      if (!trimmed) {
        return;
      }
      const index = trimmed.indexOf("=");
      if (index <= 0) {
        return;
      }
      env[trimmed.slice(0, index).trim()] = trimmed.slice(index + 1);
    });
  return env;
}

function toMcpPayload() {
  return agentForm.mcp_servers.map((item: any) => ({
    name: item.name,
    enabled: Boolean(item.enabled),
    transport: item.transport === "sse" ? "sse" : "stdio",
    command: item.command || "",
    args: parseArgs(item.args_text),
    env: parseEnv(item.env_text),
    url: item.url || "",
  }));
}

function thinkingLabel(level: string) {
  if (level === "low") {
    return t("settings.agentThinkingLow");
  }
  if (level === "high") {
    return t("settings.agentThinkingHigh");
  }
  if (level === "max") {
    return t("settings.agentThinkingMax");
  }
  if (level === "none") {
    return t("settings.agentThinkingNone");
  }
  return level;
}

function defaultContextWindow(model: string) {
  return String(model || "").toLowerCase().includes("deepseek") ? "1048576" : "128000";
}

function defaultThinkingLevel(model: string) {
  if (String(model || "").toLowerCase().includes("deepseek") || String(agentForm.base_url).includes("deepseek.com")) {
    return "high";
  }
  return "none";
}

function emptyModel() {
  return {
    id: crypto.randomUUID().replace(/-/g, ""),
    model_name: "",
    model: "",
    context_window: "128000",
    thinking_level: defaultThinkingLevel(""),
  };
}

function thinkingOptionsFor(row: any) {
  const current = modelOptions.value.find((item: any) => item.id === row?.model);
  const levels = Array.isArray(current?.thinking_levels) && current.thinking_levels.length
    ? current.thinking_levels
    : ["low", "high", "max"];
  const options = [{ value: "none", label: t("settings.agentThinkingNone") }];
  levels.forEach((level: string) => {
    options.push({ value: level, label: thinkingLabel(level) });
  });
  if (row?.thinking_level && !options.some((item) => item.value === row.thinking_level)) {
    options.push({ value: row.thinking_level, label: thinkingLabel(row.thinking_level) });
  }
  return options;
}

/** 用远程列表元数据填一行模型的显示名、窗口和默认思考等级。 */
function applyFetchedMeta(row: any, remote: any) {
  if (!row || !remote) {
    return;
  }
  row.model = remote.id || row.model;
  row.model_name = remote.name || remote.id || row.model_name;
  row.context_window = String(remote.context_window || defaultContextWindow(row.model));
  if (remote.default_thinking) {
    row.thinking_level = remote.default_thinking;
  } else {
    row.thinking_level = defaultThinkingLevel(row.model);
  }
}

function addModel() {
  const row = emptyModel();
  agentForm.models.push(row);
  if (!agentForm.current_model_id) {
    agentForm.current_model_id = row.id;
  }
}

function removeModel(index: number) {
  const removed = agentForm.models[index];
  agentForm.models.splice(index, 1);
  if (removed?.id === agentForm.current_model_id) {
    agentForm.current_model_id = agentForm.models[0]?.id || "";
  }
  void persistAgentConfig();
}

function configuredModelIds() {
  return new Set(agentForm.models.map((item: any) => String(item.model || "").trim()).filter(Boolean));
}

/** 把远程列表里尚未配置的模型直接写入表单，已有模型跳过。 */
function addFetchedModels(list: any[]) {
  // 1. 丢掉尚未填写请求模型的空行，避免和自动加入的结果叠在一起
  // 2. 跳过已在列表中的请求模型，按上限继续追加
  // 3. 还没有当前模型时，用新加入的第一条
  agentForm.models = agentForm.models.filter((item: any) => String(item.model || "").trim());
  if (agentForm.current_model_id && !agentForm.models.some((item: any) => item.id === agentForm.current_model_id)) {
    agentForm.current_model_id = agentForm.models[0]?.id || "";
  }
  const existing = configuredModelIds();
  let added = 0;
  for (const remote of list) {
    const model = String(remote?.id || "").trim();
    if (!model || existing.has(model) || agentForm.models.length >= maxModels) {
      continue;
    }
    const row = emptyModel();
    applyFetchedMeta(row, remote);
    agentForm.models.push(row);
    existing.add(model);
    added += 1;
    if (!agentForm.current_model_id) {
      agentForm.current_model_id = row.id;
    }
  }
  return added;
}

/** 把当前 Agent 表单立刻写入，并让对话面板刷新模型列表。 */
async function persistAgentConfig() {
  // 1. 用当前表单提交配置，空密钥沿用已保存值
  // 2. 失败时保留表单内容并提示原因
  try {
    await agentApi.SaveConfig(agentPayload());
  } catch (err: any) {
    agentHint.value = err?.message || t("settings.agentSaveFailed");
  }
}

function agentPayload() {
  return {
    provider: agentForm.provider,
    base_url: agentForm.base_url,
    api_key: agentForm.api_key,
    current_model_id: agentForm.current_model_id,
    models: agentForm.models.map((item: any) => ({
      id: item.id,
      model_name: item.model_name,
      model: item.model,
      context_window: Number(item.context_window) || 0,
      thinking_level: item.thinking_level,
    })),
    mcp_servers: toMcpPayload(),
    danger_commands: splitCommandRules(agentForm.danger_commands_text),
    extreme_commands: splitCommandRules(agentForm.extreme_commands_text),
  };
}

/** 把设置里的多行命令规则拆成列表。 */
function splitCommandRules(text: string) {
  return String(text || "")
    .split("\n")
    .map((item) => item.trim())
    .filter(Boolean);
}

/** 统计当前多行规则里实际生效的条数。 */
function commandRuleCount(text: string) {
  return splitCommandRules(text).length;
}

function inferPreset(provider: string, baseUrl: string) {
  const url = String(baseUrl || "").replace(/\/+$/, "");
  if (provider === "openai" && !url) {
    return "openai";
  }
  if (provider === "anthropic" && !url) {
    return "anthropic";
  }
  if (provider === "openai" && url === "https://api.deepseek.com") {
    return "deepseek";
  }
  if (provider === "anthropic" && url === "https://api.deepseek.com/anthropic") {
    return "deepseek-anthropic";
  }
  return "custom";
}

function applyPreset(preset: string) {
  agentForm.preset = preset;
  if (preset === "openai") {
    agentForm.provider = "openai";
    agentForm.base_url = "";
  } else if (preset === "anthropic") {
    agentForm.provider = "anthropic";
    agentForm.base_url = "";
  } else if (preset === "deepseek") {
    agentForm.provider = "openai";
    agentForm.base_url = "https://api.deepseek.com";
  } else if (preset === "deepseek-anthropic") {
    agentForm.provider = "anthropic";
    agentForm.base_url = "https://api.deepseek.com/anthropic";
  }
  modelOptions.value = [];
}

async function loadAgent() {
  const cfg: any = await agentApi.GetConfig();
  agentForm.provider = cfg?.provider === "anthropic" ? "anthropic" : "openai";
  agentForm.base_url = cfg?.base_url || "";
  agentForm.preset = inferPreset(agentForm.provider, agentForm.base_url);
  agentForm.api_key = "";
  agentForm.models = (cfg?.models || []).map((item: any) => ({
    id: item.id || item.model || crypto.randomUUID().replace(/-/g, ""),
    model_name: item.model_name || item.model || "",
    model: item.model || "",
    context_window: String(item.context_window || defaultContextWindow(item.model)),
    thinking_level: item.thinking_level || defaultThinkingLevel(item.model),
  }));
  agentForm.current_model_id = cfg?.current_model_id || agentForm.models[0]?.id || "";
  agentForm.has_api_key = Boolean(cfg?.has_api_key);
  modelOptions.value = [];
  agentForm.mcp_servers = (cfg?.mcp_servers || []).map((item: any) => ({
    name: item.name || "",
    enabled: item.enabled !== false,
    transport: item.transport === "sse" ? "sse" : "stdio",
    command: item.command || "",
    args_text: Array.isArray(item.args) ? item.args.join(" ") : "",
    env_text: Object.entries(item.env || {})
      .map(([key, value]) => `${key}=${value}`)
      .join("\n"),
    url: item.url || "",
  }));
  agentForm.danger_commands_text = (cfg?.danger_commands || []).join("\n");
  agentForm.extreme_commands_text = (cfg?.extreme_commands || []).join("\n");
  agentSnapshot = agentPayload();
}

function addMcp() {
  agentForm.mcp_servers.push(emptyMcp());
}

function removeMcp(index: number) {
  agentForm.mcp_servers.splice(index, 1);
}

function cancel() {
  Object.assign(form, original);
  settings.preview(original);
  if (agentSnapshot) {
    void agentApi.SaveConfig(agentSnapshot);
  }
  settled = true;
  void closePage();
}

async function save() {
  // 1. 保存外观和 Agent 配置
  // 2. 记下已落盘，避免离开页面时把预览撤回
  // 3. 关闭设置页
  await settings.save({
    ...form,
    terminal_font_size: settings.clampFontSize(Number(form.terminal_font_size)),
    editor_font_size: settings.clampFontSize(Number(form.editor_font_size)),
  });
  await agentApi.SaveConfig(agentPayload());
  Object.assign(original, settings.values);
  settled = true;
  await closePage();
}

async function fetchModels() {
  // 1. 用当前表单的协议、地址和密钥请求模型列表
  // 2. 把尚未配置的模型直接加入列表，已存在的跳过
  // 3. 立刻保存，让 Agent 面板马上看到新模型
  // 4. 失败时保留已填写的模型行
  agentBusy.value = true;
  agentHint.value = "";
  try {
    const list: any = await agentApi.ListModels(agentPayload());
    modelOptions.value = Array.isArray(list) ? list : [];
    const added = addFetchedModels(modelOptions.value);
    await persistAgentConfig();
    if (!agentHint.value) {
      agentHint.value = added
        ? t("settings.agentFetchModelsOk", { count: String(added) })
        : t("settings.agentFetchModelsExists");
    }
  } catch (err: any) {
    agentHint.value = err?.message || t("settings.agentFetchModelsFailed");
  } finally {
    agentBusy.value = false;
  }
}

async function testModel(row: any) {
  agentBusy.value = true;
  agentHint.value = "";
  try {
    await agentApi.TestModel({
      ...agentPayload(),
      current_model_id: row?.id || agentForm.current_model_id,
    });
    agentHint.value = t("settings.agentTestOk");
  } catch (err: any) {
    agentHint.value = err?.message || t("settings.agentTestFailed");
  } finally {
    agentBusy.value = false;
  }
}

function onPresetChange(value: any) {
  applyPreset(String(value || "custom"));
}

function onProviderOrUrlEdit() {
  agentForm.preset = inferPreset(agentForm.provider, agentForm.base_url);
  modelOptions.value = [];
}
</script>

<template>
  <div class="panel-shell">
    <div class="settings">
      <!-- 左侧：搜索 + 图标分类 -->
      <aside>
        <div class="search">
          <UiIcon :icon="Search" :size="15" />
          <UiInput v-model="query" :placeholder="t('settings.search')" />
        </div>
        <p v-if="!visibleNav.length" class="hint">{{ t("settings.searchEmpty") }}</p>
        <button
          v-for="item in visibleNav"
          :key="item.id"
          type="button"
          :class="{ active: section.current === item.id }"
          @click="section.current = item.id"
        >
          <UiIcon :icon="item.icon" :size="15" />
          <span>{{ item.label }}</span>
        </button>
      </aside>
      <div class="panel">
        <h1 v-if="visibleNav.length" class="section-title">{{ sectionTitle }}</h1>
        <template v-if="section.current === 'terminal'">
          <div class="setting-row">
            <span>{{ t("settings.fontSize") }}</span>
            <UiInput v-model="form.terminal_font_size" type="number" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.fontFamily") }}</span>
            <UiInput v-model="form.terminal_font" />
          </div>
        </template>
        <template v-else-if="section.current === 'editor'">
          <div class="setting-row">
            <span>{{ t("settings.editorTheme") }}</span>
            <UiSegmented v-model="form.editor_theme" :options="editorThemeOptions" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.fontSize") }}</span>
            <UiInput v-model="form.editor_font_size" type="number" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.fontFamily") }}</span>
            <UiInput v-model="form.editor_font" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.editorWrap") }}</span>
            <UiSwitch v-model="form.editor_wrap" />
          </div>
        </template>
        <template v-else-if="section.current === 'appearance'">
          <div class="setting-row">
            <span>{{ t("settings.language") }}</span>
            <UiSegmented v-model="form.language" :options="languageOptions" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.confirmClose") }}</span>
            <UiSwitch v-model="form.confirm_close" />
          </div>
        </template>
        <template v-else-if="section.current === 'agent'">
          <div class="setting-row">
            <span>{{ t("settings.agentPreset") }}</span>
            <UiSelect :model-value="agentForm.preset" :options="presetOptions" @update:model-value="onPresetChange" />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.agentProvider") }}</span>
            <UiSelect
              v-model="agentForm.provider"
              :options="[
                { value: 'openai', label: t('settings.agentProviderOpenAI') },
                { value: 'anthropic', label: t('settings.agentProviderAnthropic') },
              ]"
              @update:model-value="onProviderOrUrlEdit"
            />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.agentBaseUrl") }}</span>
            <UiInput
              v-model="agentForm.base_url"
              :placeholder="t('settings.agentBaseUrlHint')"
              @update:model-value="onProviderOrUrlEdit"
            />
          </div>
          <div class="setting-row">
            <span>{{ t("settings.agentApiKey") }}</span>
            <UiInput
              v-model="agentForm.api_key"
              type="password"
              :placeholder="agentForm.has_api_key ? t('settings.agentApiKeyKeep') : t('settings.agentApiKeyHint')"
            />
          </div>
          <div class="model-field">
            <div class="model-head">
              <span>{{ t("settings.agentModel") }}</span>
              <div class="model-head-actions">
                <UiButton :disabled="agentBusy" @click="fetchModels">{{ t("settings.agentFetchModels") }}</UiButton>
                <UiButton @click="addModel">{{ t("settings.agentModelAdd") }}</UiButton>
              </div>
            </div>
            <p v-if="!agentForm.models.length" class="hint">{{ t("settings.agentModelEmpty") }}</p>
            <!-- 每行横排：显示名、请求模型、上下文窗口、思考等级、测试、删除 -->
            <div v-for="(item, index) in agentForm.models" :key="item.id" class="model-card">
              <div class="model-row">
                <label>
                  {{ t("settings.agentModelName") }}
                  <UiInput v-model="item.model_name" :placeholder="t('settings.agentModelNameHint')" />
                </label>
                <label>
                  {{ t("settings.agentModelId") }}
                  <UiInput v-model="item.model" :placeholder="t('settings.agentModelHint')" />
                </label>
                <label>
                  {{ t("settings.agentContextWindow") }}
                  <UiInput v-model="item.context_window" type="number" :placeholder="t('settings.agentContextWindowHint')" />
                </label>
                <label>
                  {{ t("settings.agentThinkingLevel") }}
                  <UiSelect v-model="item.thinking_level" :options="thinkingOptionsFor(item)" />
                </label>
                <UiButton icon :disabled="agentBusy" :title="t('settings.agentTest')" @click="testModel(item)">
                  <UiIcon :icon="FlaskConical" :size="15" />
                </UiButton>
                <UiButton icon variant="danger" :title="t('settings.agentModelRemove')" @click="removeModel(index)">
                  <UiIcon :icon="Trash2" :size="15" />
                </UiButton>
              </div>
            </div>
          </div>
          <div class="model-field">
            <div class="model-head">
              <span>{{ t("settings.agentDangerCommands") }}</span>
            </div>
            <p class="hint">{{ t("settings.agentDangerCommandsHint") }}</p>
            <!-- 危险命令：等宽多行输入，底部显示有效规则条数 -->
            <div class="rules-box">
              <textarea
                v-model="agentForm.danger_commands_text"
                class="rules"
                rows="8"
                spellcheck="false"
                :placeholder="t('settings.agentCommandRulesHint')"
              />
              <span class="rules-count">{{ t("settings.agentCommandRuleCount", { count: commandRuleCount(agentForm.danger_commands_text) }) }}</span>
            </div>
          </div>
          <div class="model-field">
            <div class="model-head">
              <span>{{ t("settings.agentExtremeCommands") }}</span>
            </div>
            <p class="hint">{{ t("settings.agentExtremeCommandsHint") }}</p>
            <!-- 极高风险命令：同样按一行一条编辑 -->
            <div class="rules-box">
              <textarea
                v-model="agentForm.extreme_commands_text"
                class="rules"
                rows="8"
                spellcheck="false"
                :placeholder="t('settings.agentCommandRulesHint')"
              />
              <span class="rules-count">{{ t("settings.agentCommandRuleCount", { count: commandRuleCount(agentForm.extreme_commands_text) }) }}</span>
            </div>
          </div>
          <div class="agent-actions">
            <span v-if="agentHint" class="hint">{{ agentHint }}</span>
          </div>
        </template>
        <template v-else-if="section.current === 'mcp'">
          <div class="mcp-head">
            <strong>{{ t("settings.agentMcp") }}</strong>
            <UiButton @click="addMcp">{{ t("settings.agentMcpAdd") }}</UiButton>
          </div>
          <p v-if="!agentForm.mcp_servers.length" class="hint">{{ t("settings.agentMcpEmpty") }}</p>
          <article v-for="(item, index) in agentForm.mcp_servers" :key="index" class="mcp-card">
            <div class="setting-row compact">
              <span>{{ t("settings.agentMcpEnabled") }}</span>
              <UiSwitch v-model="item.enabled" />
            </div>
            <label>{{ t("settings.agentMcpName") }}<UiInput v-model="item.name" /></label>
            <label>
              {{ t("settings.agentMcpTransport") }}
              <UiSelect
                v-model="item.transport"
                :options="[
                  { value: 'stdio', label: 'stdio' },
                  { value: 'sse', label: 'sse' },
                ]"
              />
            </label>
            <template v-if="item.transport === 'sse'">
              <label>{{ t("settings.agentMcpUrl") }}<UiInput v-model="item.url" /></label>
            </template>
            <template v-else>
              <label>{{ t("settings.agentMcpCommand") }}<UiInput v-model="item.command" /></label>
              <label>{{ t("settings.agentMcpArgs") }}<UiInput v-model="item.args_text" :placeholder="t('settings.agentMcpArgsHint')" /></label>
              <label>
                {{ t("settings.agentMcpEnv") }}
                <textarea v-model="item.env_text" rows="3" :placeholder="t('settings.agentMcpEnvHint')" />
              </label>
            </template>
            <UiButton variant="danger" @click="removeMcp(index)">{{ t("settings.agentMcpRemove") }}</UiButton>
          </article>
        </template>
      </div>
    </div>
    <div class="footer">
      <UiButton @click="cancel">{{ t("dialog.cancel") }}</UiButton>
      <UiButton variant="primary" @click="save">{{ t("dialog.ok") }}</UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.panel-shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.settings {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 220px 1fr;
}
aside {
  padding: 16px 12px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  background: var(--bg-sidebar);
  overflow: auto;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  margin-bottom: 10px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  background: var(--bg-elevated);
  color: var(--text-muted);
  box-shadow: var(--card-shadow);
}
.search :deep(.ui-input) {
  flex: 1;
  min-width: 0;
  height: 32px;
  padding-left: 0;
  border: 0;
  background: transparent;
  box-shadow: none;
}
aside button {
  border: 0;
  background: transparent;
  text-align: left;
  padding: 8px 10px;
  border-radius: 10px;
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-muted);
}
aside button:hover {
  background: var(--bg-hover);
  color: var(--text);
}
aside button:active {
  background: var(--bg-press);
}
aside button.active {
  background: var(--bg-active);
  color: var(--text);
}
.panel {
  padding: 22px 32px 28px;
  display: grid;
  gap: 0;
  align-content: start;
  overflow: auto;
  background: var(--bg);
}
.section-title {
  margin: 0 0 10px;
  font-size: 22px;
  font-weight: 650;
}
.setting-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 52px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}
.setting-row > span {
  flex: 1;
  min-width: 0;
}
.setting-row :deep(.ui-input),
.setting-row :deep(.ui-select) {
  width: min(320px, 52%);
  flex-shrink: 0;
}
.setting-row.compact {
  border-bottom: 0;
  min-height: 36px;
  padding: 0;
}
label {
  display: grid;
  gap: 6px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 0;
  background: var(--bg);
}
textarea {
  width: 100%;
  resize: vertical;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: 10px;
  padding: 8px 10px;
  outline: none;
}
textarea:hover {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
}
textarea:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
.rules-box {
  position: relative;
}
.rules {
  display: block;
  min-height: 196px;
  padding: 10px 12px 28px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  line-height: 22px;
  tab-size: 2;
  white-space: pre;
  overflow: auto;
}
.rules-count {
  position: absolute;
  right: 12px;
  bottom: 8px;
  color: var(--text-muted);
  font-size: 12px;
  pointer-events: none;
}
.agent-actions,
.mcp-head,
.model-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.model-field {
  display: grid;
  gap: 6px;
  margin-top: 16px;
}
.model-head {
  justify-content: space-between;
}
.model-head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.model-card {
  display: grid;
  gap: 8px;
  padding: 10px;
  border: 0;
  border-radius: 12px;
  background: var(--bg-elevated);
  box-shadow: var(--card-shadow);
}
.model-row {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1.2fr) 118px minmax(108px, 0.9fr) 32px 32px;
  gap: 8px;
  align-items: end;
}
.model-row label {
  min-width: 0;
  color: var(--text-muted);
  font-size: 12px;
}
.model-row :deep(.ui-select-trigger) {
  min-height: 32px;
  padding: 0 10px;
}
.mcp-head {
  justify-content: space-between;
  margin-top: 8px;
}
.mcp-card {
  display: grid;
  gap: 10px;
  padding: 12px;
  border: 0;
  border-radius: 12px;
  background: var(--bg-elevated);
  box-shadow: var(--card-shadow);
}
.hint {
  color: var(--text-muted);
  font-size: 12px;
}
</style>
