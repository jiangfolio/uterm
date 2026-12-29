<script setup lang="ts">
import { nextTick, ref } from "vue";
import { Send } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";

const { t } = useI18n();
const draft = ref("");
const listEl = ref<HTMLElement | null>(null);
const messages = ref<any[]>([
  { id: "welcome", role: "assistant", text: t("agent.welcome") },
]);

const suggestions = [t("agent.suggestDisk"), t("agent.suggestLog"), t("agent.suggestNginx")];

/** 把演示对话滚到最新一条。 */
async function scrollBottom() {
  await nextTick();
  const el = listEl.value;
  if (!el) {
    return;
  }
  el.scrollTop = el.scrollHeight;
}

/** 演示发送：本地追加用户消息和占位回复，不调用真实模型。 */
async function send(text = draft.value) {
  // 1. 去掉空白，空内容不发送
  // 2. 追加用户气泡并清空输入
  // 3. 追加演示回复，标明尚未接入真实 Agent
  const content = String(text || "").trim();
  if (!content) {
    return;
  }
  messages.value.push({ id: `u-${Date.now()}`, role: "user", text: content });
  draft.value = "";
  await scrollBottom();
  messages.value.push({
    id: `a-${Date.now()}`,
    role: "assistant",
    text: t("agent.demoReply"),
  });
  await scrollBottom();
}

function onKey(event: KeyboardEvent) {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    void send();
  }
}
</script>

<template>
  <!-- AI Agent 演示面板：对话区和输入栏，真实能力后续再接 -->
  <div class="panel">
    <p class="demo">{{ t("agent.demoHint") }}</p>
    <div ref="listEl" class="list">
      <article v-for="item in messages" :key="item.id" class="msg" :class="item.role">
        <span>{{ item.role === "user" ? t("agent.you") : t("agent.name") }}</span>
        <p>{{ item.text }}</p>
      </article>
    </div>
    <div class="suggest">
      <button v-for="item in suggestions" :key="item" type="button" @click="send(item)">
        {{ item }}
      </button>
    </div>
    <div class="composer">
      <textarea
        v-model="draft"
        rows="3"
        wrap="soft"
        :placeholder="t('agent.placeholder')"
        @keydown="onKey"
      />
      <UiButton variant="primary" icon :title="t('agent.send')" :disabled="!draft.trim()" @click="send()">
        <UiIcon :icon="Send" :size="15" />
      </UiButton>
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
.demo {
  margin: 0;
  padding: 6px 8px;
  border-radius: $radius-sm;
  background: var(--bg-active);
  color: var(--accent);
  font-size: 12px;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.msg {
  max-width: 92%;
  display: grid;
  gap: 4px;
}
.msg span {
  font-size: 11px;
  color: var(--text-muted);
}
.msg p {
  margin: 0;
  padding: 8px 10px;
  border-radius: $radius-sm;
  background: var(--bg-muted);
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13px;
  line-height: 1.45;
}
.msg.user {
  align-self: flex-end;
}
.msg.user span {
  text-align: right;
}
.msg.user p {
  background: var(--bg-active);
}
.suggest {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.suggest button {
  border: 1px solid var(--border);
  background: var(--bg);
  border-radius: 999px;
  padding: 4px 8px;
  color: var(--text-muted);
  font-size: 12px;
}
.suggest button:hover {
  background: var(--bg-hover);
  color: var(--text);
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
