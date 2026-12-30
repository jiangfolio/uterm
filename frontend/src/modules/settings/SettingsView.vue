<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { hidePanelWindow, onPanelShow, revealCurrentWindow } from "@/services/panel";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import { agentApi } from "@/services/api";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const win = useWindowStore();
const { t } = useI18n();
const form = reactive({ ...settings.values });
const original = { ...settings.values };
const section = reactive({ current: "appearance" });
const agentForm = reactive({
  preset: "openai",
  provider: "openai",
  base_url: "",
  api_key: "",
  models: [] as any[],
  current_model_id: "",
  has_api_key: false,
  mcp_servers: [] as any[],
});
const agentHint = ref("");
const agentBusy = ref(false);
const modelOptions = ref<any[]>([]);
const maxModels = 32;
let agentSnapshot: any = null;
const presetOptions = computed(() => [
  { value: "openai", label: t("settings.agentPresetOpenAI") },
  { value: "anthropic", label: t("settings.agentPresetAnthropic") },
  { value: "deepseek", label: t("settings.agentPresetDeepSeek") },
  { value: "deepseek-anthropic", label: t("settings.agentPresetDeepSeekAnthropic") },
  { value: "custom", label: t("settings.agentPresetCustom") },
]);

async function hydrate() {
  // 1. 加载外观设置和窗口信息
  // 2. 同步表单
  // 3. 单独加载 Agent 配置，密钥不回填明文
  await Promise.all([settings.load(), win.bootstrapPanel(), loadAgent()]);
  Object.assign(form, settings.values);
  Object.assign(original, settings.values);
}

let offShow: (() => void) | null = null;

onMounted(async () => {
  await hydrate();
  await revealCurrentWindow();
  offShow = onPanelShow((name) => {
    if (!name || name === "settings") {
      void hydrate();
    }
  });
});

onUnmounted(() => {
  offShow?.();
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
  };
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
  void hidePanelWindow();
}

async function save() {
  await settings.save({
    ...form,
    terminal_font_size: settings.clampFontSize(Number(form.terminal_font_size)),
  });
  await agentApi.SaveConfig(agentPayload());
  void hidePanelWindow();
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
      <aside>
        <button type="button" :class="{ active: section.current === 'terminal' }" @click="section.current = 'terminal'">
          {{ t("settings.terminal") }}
        </button>
        <button type="button" :class="{ active: section.current === 'appearance' }" @click="section.current = 'appearance'">
          {{ t("settings.appearance") }}
        </button>
        <button type="button" :class="{ active: section.current === 'agent' }" @click="section.current = 'agent'">
          {{ t("settings.agent") }}
        </button>
      </aside>
      <div class="panel">
        <template v-if="section.current === 'terminal'">
          <label>{{ t("settings.fontSize") }}<UiInput v-model="form.terminal_font_size" type="number" /></label>
          <label>{{ t("settings.fontFamily") }}<UiInput v-model="form.terminal_font" /></label>
        </template>
        <template v-else-if="section.current === 'appearance'">
          <label>
            {{ t("settings.language") }}
            <UiSelect
              v-model="form.language"
              :options="[
                { value: 'auto', label: t('settings.languageAuto') },
                { value: 'zh-CN', label: t('settings.languageZh') },
                { value: 'en', label: t('settings.languageEn') },
              ]"
            />
          </label>
          <label class="row"><input v-model="form.confirm_close" type="checkbox" /> {{ t("settings.confirmClose") }}</label>
        </template>
        <template v-else>
          <label>
            {{ t("settings.agentPreset") }}
            <UiSelect :model-value="agentForm.preset" :options="presetOptions" @update:model-value="onPresetChange" />
          </label>
          <label>
            {{ t("settings.agentProvider") }}
            <UiSelect
              v-model="agentForm.provider"
              :options="[
                { value: 'openai', label: t('settings.agentProviderOpenAI') },
                { value: 'anthropic', label: t('settings.agentProviderAnthropic') },
              ]"
              @update:model-value="onProviderOrUrlEdit"
            />
          </label>
          <label>
            {{ t("settings.agentBaseUrl") }}
            <UiInput
              v-model="agentForm.base_url"
              :placeholder="t('settings.agentBaseUrlHint')"
              @update:model-value="onProviderOrUrlEdit"
            />
          </label>
          <label>
            {{ t("settings.agentApiKey") }}
            <UiInput
              v-model="agentForm.api_key"
              type="password"
              :placeholder="agentForm.has_api_key ? t('settings.agentApiKeyKeep') : t('settings.agentApiKeyHint')"
            />
          </label>
          <div class="model-field">
            <div class="model-head">
              <span>{{ t("settings.agentModel") }}</span>
              <div class="model-head-actions">
                <UiButton :disabled="agentBusy" @click="fetchModels">{{ t("settings.agentFetchModels") }}</UiButton>
                <UiButton @click="addModel">{{ t("settings.agentModelAdd") }}</UiButton>
              </div>
            </div>
            <p v-if="!agentForm.models.length" class="hint">{{ t("settings.agentModelEmpty") }}</p>
            <!-- 每行横排：显示名、请求模型、上下文窗口、思考等级 -->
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
              </div>
              <div class="model-row-actions">
                <UiButton :disabled="agentBusy" @click="testModel(item)">{{ t("settings.agentTest") }}</UiButton>
                <UiButton variant="danger" @click="removeModel(index)">{{ t("settings.agentModelRemove") }}</UiButton>
              </div>
            </div>
          </div>
          <div class="agent-actions">
            <span v-if="agentHint" class="hint">{{ agentHint }}</span>
          </div>
          <div class="mcp-head">
            <strong>{{ t("settings.agentMcp") }}</strong>
            <UiButton @click="addMcp">{{ t("settings.agentMcpAdd") }}</UiButton>
          </div>
          <p v-if="!agentForm.mcp_servers.length" class="hint">{{ t("settings.agentMcpEmpty") }}</p>
          <article v-for="(item, index) in agentForm.mcp_servers" :key="index" class="mcp-card">
            <label class="row"><input v-model="item.enabled" type="checkbox" /> {{ t("settings.agentMcpEnabled") }}</label>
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
  grid-template-columns: 180px 1fr;
}
aside {
  border-right: 1px solid var(--border);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
aside button {
  border: 0;
  background: transparent;
  text-align: left;
  padding: 8px 10px;
  border-radius: $radius-sm;
}
aside button:hover {
  background: var(--bg-hover);
}
aside button:active {
  background: var(--bg-press);
}
aside button.active {
  background: var(--bg-active);
}
.panel {
  padding: 16px;
  display: grid;
  gap: 12px;
  align-content: start;
  overflow: auto;
}
label {
  display: grid;
  gap: 6px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
textarea {
  width: 100%;
  resize: vertical;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: $radius-sm;
  padding: 8px 10px;
  outline: none;
}
textarea:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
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
}
.model-head {
  justify-content: space-between;
}
.model-head-actions,
.model-row-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.model-card {
  display: grid;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: $radius-sm;
  background: var(--bg-elevated);
}
.model-row {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1.2fr) 118px minmax(108px, 0.9fr);
  gap: 10px;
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
  border: 1px solid var(--border);
  border-radius: $radius-sm;
  background: var(--bg-elevated);
}
.hint {
  color: var(--text-muted);
  font-size: 12px;
}
</style>
