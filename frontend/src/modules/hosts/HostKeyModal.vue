<script setup lang="ts">
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import { windowApi } from "@/services/api";

const props = defineProps({
  dialogId: { type: String, required: true },
  prompt: { type: Object, required: true },
});
const { t } = useI18n();

async function resolve(accept: boolean) {
  await windowApi.SubmitDialog({
    dialog_id: props.dialogId,
    kind: "host_key",
    ok: accept,
    value: "",
  });
}
</script>

<template>
  <div class="host-key">
    <div class="body">
      <p v-if="prompt.mismatch" class="warn">{{ t("hostKey.mismatch") }}</p>
      <p>{{ t("hostKey.host", { address: prompt.address, port: prompt.port }) }}</p>
      <p>{{ prompt.key_type }}</p>
      <code>{{ prompt.fingerprint }}</code>
    </div>
    <div class="footer">
      <UiButton @click="resolve(false)">{{ t("dialog.cancel") }}</UiButton>
      <UiButton variant="primary" @click="resolve(true)">{{ t("dialog.ok") }}</UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.host-key {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 16px 20px;
  display: grid;
  gap: 8px;
  align-content: start;
}
.warn {
  color: var(--danger);
}
code {
  word-break: break-all;
  background: var(--bg-muted);
  padding: 8px;
  border-radius: $radius-sm;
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
</style>
