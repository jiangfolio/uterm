<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import PasswordField from "./PasswordField.vue";
import { hostsApi, terminalApi, windowApi } from "@/services/api";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";

const props = defineProps({
  dialogId: { type: String, default: "" },
  host: { type: Object, default: () => ({}) },
});
const emit = defineEmits(["close"]);

const hosts = useHostsStore();
const win = useWindowStore();
const { t } = useI18n();
const source = computed(() => (props.host || {}) as any);
const testing = ref(false);
const saving = ref(false);
const testHint = ref("");
const testOk = ref(false);
let fillSeq = 0;
const form = reactive({
  id: "",
  group_id: "",
  name: "",
  address: "",
  port: 22,
  username: "root",
  auth_type: "password",
  private_key_path: "",
  remark: "",
  password: "",
  passphrase: "",
  keep_password: false,
  keep_passphrase: false,
});

async function fillForm(item: any) {
  // 1. 回填主机基础字段
  // 2. 编辑已保存主机时解密凭据并写入密码框
  // 3. 读取失败则保持空值，保存时继续沿用原密文
  const seq = ++fillSeq;
  form.id = item.id || "";
  form.group_id = item.group_id || "";
  form.name = item.name || "";
  form.address = item.address || "";
  form.port = item.port || 22;
  form.username = item.username || "root";
  form.auth_type = item.auth_type || "password";
  form.private_key_path = item.private_key_path || "";
  form.remark = item.remark || "";
  form.password = "";
  form.passphrase = "";
  form.keep_password = Boolean(item.has_password);
  form.keep_passphrase = Boolean(item.has_passphrase);
  if (!form.id) {
    return;
  }
  try {
    const secret = await hostsApi.GetHostSecret(form.id);
    if (seq !== fillSeq) {
      return;
    }
    form.password = secret?.password || "";
    form.passphrase = secret?.passphrase || "";
    form.keep_password = false;
    form.keep_passphrase = false;
  } catch (err: any) {
    if (seq !== fillSeq) {
      return;
    }
    win.showToast(err?.message || t("hostEditor.secretFailed"));
  }
}

onMounted(async () => {
  await hosts.load();
  await fillForm(source.value);
});

watch(source, (item) => {
  void fillForm(item || {});
}, { deep: true });

const groupOptions = computed(() => [
  { value: "", label: t("hosts.ungrouped") },
  ...hosts.groups.map((group) => ({ value: group.id, label: group.name })),
]);
const authOptions = computed(() => [
  { value: "password", label: t("hostEditor.passwordAuth") },
  { value: "private_key", label: t("hostEditor.keyAuth") },
  { value: "agent", label: t("hostEditor.agentAuth") },
]);

/** 关闭编辑：系统弹窗走回传，当前窗口浮层走事件。 */
async function close(ok: boolean) {
  if (props.dialogId) {
    await windowApi.SubmitDialog({
      dialog_id: props.dialogId,
      kind: "host_editor",
      ok,
      value: "",
    });
    return;
  }
  emit("close", Boolean(ok));
}

function formPayload() {
  const address = String(form.address || "").trim();
  const name = String(form.name || "").trim() || address;
  return {
    ...form,
    name,
    address,
    port: Number(form.port) || 22,
  };
}

async function testConnection() {
  // 1. 用当前表单发起探测，未保存的修改也会参与
  // 2. 成功或失败都用底部提示告知结果
  testing.value = true;
  testHint.value = "";
  try {
    await terminalApi.TestConnection(formPayload());
    testOk.value = true;
    testHint.value = t("hostEditor.testOk");
  } catch (err: any) {
    testOk.value = false;
    testHint.value = err?.message || t("hostEditor.testFailed");
  } finally {
    testing.value = false;
  }
}

async function save() {
  saving.value = true;
  try {
    await hostsApi.SaveHost(formPayload());
    await close(true);
  } catch (err: any) {
    win.showToast(err?.message || t("hostEditor.saveFailed"));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <!-- 主机编辑：内容区滚动，底部操作栏固定 -->
  <div class="editor">
    <div class="form">
      <span class="label">{{ t("hostEditor.label") }}</span>
      <UiInput class="span-3" v-model="form.name" :placeholder="t('hostEditor.labelOptional')" />

      <span class="label">{{ t("hostEditor.address") }}</span>
      <UiInput v-model="form.address" />
      <span class="label short">{{ t("hostEditor.port") }}</span>
      <UiInput v-model="form.port" />

      <span class="label">{{ t("hostEditor.username") }}</span>
      <UiInput v-model="form.username" />
      <span class="label short">{{ t("hostEditor.group") }}</span>
      <UiSelect v-model="form.group_id" :options="groupOptions" />

      <span class="label">{{ t("hostEditor.auth") }}</span>
      <UiSelect class="span-3" v-model="form.auth_type" :options="authOptions" />

      <template v-if="form.auth_type !== 'private_key'">
        <span class="label">{{ t("hostEditor.password") }}</span>
        <PasswordField class="span-3" v-model="form.password" />
      </template>
      <template v-else>
        <span class="label">{{ t("hostEditor.privateKey") }}</span>
        <UiInput class="span-3" v-model="form.private_key_path" />
        <span class="label">{{ t("hostEditor.passphrase") }}</span>
        <PasswordField class="span-3" v-model="form.passphrase" />
      </template>
      <div v-if="testHint" class="toast" :class="{ ok: testOk }">{{ testHint }}</div>
      <div v-if="win.toast" class="toast">{{ win.toast }}</div>
    </div>
    <div class="footer">
      <UiButton :disabled="testing || saving" @click="testConnection">
        {{ testing ? t("hostEditor.testing") : t("hostEditor.test") }}
      </UiButton>
      <div class="footer-actions">
        <UiButton :disabled="saving" @click="close(false)">{{ t("dialog.cancel") }}</UiButton>
        <UiButton variant="primary" :disabled="saving || testing" @click="save">{{ t("dialog.ok") }}</UiButton>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.editor {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.form {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 72px minmax(0, 1.4fr) 48px minmax(0, 1fr);
  gap: 12px 12px;
  align-items: center;
  align-content: start;
  padding: 18px 16px;
  overflow: auto;
}
.label {
  font-size: 13px;
  color: var(--text-muted);
  text-align: right;
  line-height: 1.3;
}
.span-3 {
  grid-column: 2 / -1;
}
.toast {
  grid-column: 1 / -1;
  color: var(--danger);
  font-size: 12px;
}
.toast.ok {
  color: var(--accent);
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  padding: 12px 16px;
  border-top: 0;
  background: transparent;
}
.footer-actions {
  display: flex;
  gap: 8px;
}
</style>
