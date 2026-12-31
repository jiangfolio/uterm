<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import { useAppDialogStore } from "@/stores/appDialog";

const dialog = useAppDialogStore();
const { t } = useI18n();
const rootEl = ref<HTMLElement | null>(null);

watch(
  () => dialog.open,
  async (open) => {
    if (!open || dialog.kind !== "prompt") {
      return;
    }
    // 1. 等输入框渲染出来
    // 2. 聚焦并选中已有文本，方便直接改名
    await nextTick();
    const input = rootEl.value?.querySelector("input") as HTMLInputElement | null;
    input?.focus();
    input?.select();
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
  <!-- 输入和确认盖在当前窗口上，不再弹出系统窗口 -->
  <div v-if="dialog.open" ref="rootEl" class="mask" @click="dialog.cancel()">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ dialog.title }}</strong>
      </header>
      <UiInput
        v-if="dialog.kind === 'prompt'"
        v-model="dialog.value"
        :placeholder="dialog.title"
        @keyup.enter="dialog.accept()"
      />
      <p v-else class="message">{{ dialog.message }}</p>
      <footer>
        <UiButton @click="dialog.cancel()">{{ t("dialog.cancel") }}</UiButton>
        <UiButton :variant="dialog.kind === 'confirm' && dialog.danger ? 'danger' : 'primary'" @click="dialog.accept()">
          {{ t("dialog.ok") }}
        </UiButton>
      </footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 70;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(380px, calc(100% - 48px));
  display: grid;
  gap: 14px;
  padding: 16px;
  border-radius: 16px;
  background: var(--bg);
  box-shadow: var(--shadow);
}
header strong {
  font-size: 15px;
}
.message {
  margin: 0;
  color: var(--text);
  font-size: 13px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}
footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
