<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { useAppDialogStore } from "@/stores/appDialog";

const dialog = useAppDialogStore();
const { t } = useI18n();
const rootEl = ref<HTMLElement | null>(null);
const promptError = computed(() => dialog.promptError);
const promptBlocked = computed(() => dialog.kind === "prompt" && (!String(dialog.value || "").trim() || Boolean(promptError.value)));

watch(
  () => dialog.open,
  async (open) => {
    if (!open || (dialog.kind !== "prompt" && dialog.kind !== "password")) {
      return;
    }
    // 1. 等输入框渲染出来
    // 2. 普通输入框选中已有文本；密码框只聚焦，避免明文闪现
    await nextTick();
    const input = rootEl.value?.querySelector("input") as HTMLInputElement | null;
    input?.focus();
    if (dialog.kind === "prompt") {
      input?.select();
    }
  },
);

/** Esc 取消，输入框回车确认。 */
function onKey(event: KeyboardEvent) {
  if (!dialog.open) {
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    dialog.cancel();
  }
}

onMounted(() => window.addEventListener("keydown", onKey));
onUnmounted(() => {
  window.removeEventListener("keydown", onKey);
  if (dialog.open) {
    dialog.cancel();
  }
});
</script>

<template>
  <!-- 输入、确认和传输冲突盖在当前窗口上，不再弹出系统窗口 -->
  <div v-if="dialog.open" ref="rootEl" class="mask" @click="dialog.cancel()">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ dialog.title }}</strong>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="dialog.cancel()">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <template v-if="dialog.kind === 'prompt'">
        <UiInput
          v-model="dialog.value"
          :placeholder="dialog.title"
          @keyup.enter="dialog.accept()"
        />
        <!-- 名称不合法或重名时，确认按钮不可用，并在输入框下给出红字 -->
        <p v-if="promptError" class="field-error">{{ promptError }}</p>
      </template>
      <template v-else-if="dialog.kind === 'password'">
        <p v-if="dialog.message" class="message">{{ dialog.message }}</p>
        <!-- 密码认证只走密文框，确认前不回显 -->
        <UiInput
          v-model="dialog.value"
          type="password"
          :placeholder="dialog.title"
          @keyup.enter="dialog.accept()"
        />
      </template>
      <p v-else class="message">{{ dialog.message }}</p>
      <!-- 同名冲突可一次应用到后续冲突项 -->
      <label v-if="dialog.kind === 'conflict'" class="apply">
        <input v-model="dialog.applyAll" type="checkbox" />
        <span>{{ t("sftp.applyAllConflicts") }}</span>
      </label>
      <footer>
        <UiButton v-if="dialog.kind === 'update'" @click="dialog.skip()">{{ dialog.skipText }}</UiButton>
        <UiButton v-else @click="dialog.cancel()">{{ dialog.cancelText || t("dialog.cancel") }}</UiButton>
        <UiButton v-if="dialog.kind === 'conflict'" @click="dialog.skip()">{{ t("sftp.skip") }}</UiButton>
        <UiButton
          :variant="dialog.kind === 'confirm' && dialog.danger ? 'danger' : 'primary'"
          :disabled="promptBlocked"
          @click="dialog.accept()"
        >
          {{ dialog.okText || (dialog.kind === "conflict" ? t("sftp.overwrite") : t("dialog.ok")) }}
        </UiButton>
      </footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(380px, calc(100% - 48px));
  display: grid;
  gap: 14px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
header strong {
  font-size: 15px;
}
.icon-close {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
}
.icon-close:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.message {
  margin: 0;
  color: var(--text);
  font-size: 13px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}
.field-error {
  margin: -6px 0 0;
  color: var(--danger);
  font-size: 12px;
  line-height: 1.4;
}
.apply {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-muted);
  font-size: 12px;
}
footer {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
