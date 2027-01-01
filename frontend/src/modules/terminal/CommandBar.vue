<script setup lang="ts">
import { ref } from "vue";
import { SendHorizontal } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";
import { sendTerminalInput } from "@/services/terminalStream";

const props = defineProps({
  sessionId: { type: String, required: true },
  disabled: { type: Boolean, default: false },
});

const { t } = useI18n();
const text = ref("");

/** 把输入框内容送到当前终端；空内容不发送。 */
function send() {
  // 1. 断开或空内容直接返回
  // 2. 多行按原样写入，末尾补回车
  // 3. 发送后清空输入框
  if (props.disabled) {
    return;
  }
  const command = String(text.value || "");
  if (!command.trim()) {
    return;
  }
  const payload = command.endsWith("\n") || command.endsWith("\r") ? command.replace(/\n/g, "\r") : `${command.replace(/\n/g, "\r")}\r`;
  sendTerminalInput(props.sessionId, payload);
  text.value = "";
}

/** Enter 发送，Shift+Enter 换行。 */
function onKey(event: KeyboardEvent) {
  if (event.key !== "Enter" || event.shiftKey) {
    return;
  }
  event.preventDefault();
  send();
}
</script>

<template>
  <!-- 终端底部命令栏：多行输入，Enter 发送 -->
  <div class="cmd-bar">
    <span class="prompt">&gt;</span>
    <textarea
      v-model="text"
      rows="1"
      :disabled="disabled"
      :placeholder="t('terminal.cmdPlaceholder')"
      @keydown="onKey"
    />
    <button class="send" type="button" :disabled="disabled" :title="t('terminal.cmdSend')" @click="send">
      <UiIcon :icon="SendHorizontal" :size="14" />
    </button>
  </div>
</template>

<style scoped lang="scss">
.cmd-bar {
  flex-shrink: 0;
  display: flex;
  align-items: flex-end;
  gap: 8px;
  padding: 8px 10px;
  border-top: 1px solid var(--border);
  background: var(--bg-elevated);
}
.prompt {
  color: var(--text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  line-height: 28px;
}
textarea {
  flex: 1;
  min-width: 0;
  min-height: 28px;
  max-height: 96px;
  resize: none;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--text);
  font: inherit;
  line-height: 20px;
}
.send {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
}
.send:hover:not(:disabled) {
  background: var(--bg-hover);
  color: var(--text);
}
</style>
