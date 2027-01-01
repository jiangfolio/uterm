<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { File, Folder, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";

const props = defineProps({
  open: { type: Boolean, default: false },
  name: { type: String, default: "" },
  path: { type: String, default: "" },
  mode: { type: String, default: "" },
  count: { type: Number, default: 1 },
  hasDir: { type: Boolean, default: false },
  applying: { type: Boolean, default: false },
});
const emit = defineEmits(["close", "apply"]);
const { t } = useI18n();
const bits = ref(parseModeBits(props.mode));
const recursive = ref(false);
const octal = ref(formatOctal(bits.value));

const rows = computed(() => [
  { id: "owner", label: t("sftp.permOwner"), shift: 6 },
  { id: "group", label: t("sftp.permGroup"), shift: 3 },
  { id: "other", label: t("sftp.permOther"), shift: 0 },
]);
const symbolic = computed(() => formatSymbolic(bits.value));

watch(
  () => [props.open, props.mode],
  () => {
    if (!props.open) {
      return;
    }
    // 1. 打开时按当前文件权限回填勾选
    // 2. 同步八进制输入，目录才允许递归
    bits.value = parseModeBits(props.mode);
    octal.value = formatOctal(bits.value);
    recursive.value = false;
  },
);

/** 读取某一类主体的读/写/执行位。 */
function hasBit(shift: number, flag: number) {
  return (bits.value & (flag << shift)) !== 0;
}

/** 切换读/写/执行，并回写八进制。 */
function toggleBit(shift: number, flag: number) {
  bits.value ^= flag << shift;
  octal.value = formatOctal(bits.value);
}

/** 切换 setuid / setgid / sticky。 */
function toggleSpecial(flag: number) {
  bits.value ^= flag;
  octal.value = formatOctal(bits.value);
}

/** 按八进制输入同步勾选；非法字符直接忽略。 */
function onOctal(value: any) {
  const text = String(value || "").replace(/[^0-7]/g, "").slice(0, 4);
  octal.value = text;
  if (!text) {
    return;
  }
  bits.value = Number.parseInt(text, 8) & 0o7777;
}

/** 确认当前权限并交给文件面板提交。 */
function apply() {
  if (props.applying) {
    return;
  }
  emit("apply", { mode: bits.value, recursive: Boolean(recursive.value && props.hasDir) });
}

/** 从 ls 风格权限串解析 unix 位；解析失败时回落到 0644。 */
function parseModeBits(mode: string) {
  const text = String(mode || "").trim();
  const body = text.length >= 9 ? text.slice(-9) : text;
  if (body.length < 9) {
    return 0o644;
  }
  const read = (ch: string, flag: number) => ("rwxsStT".includes(ch) && ch !== "-" ? flag : 0);
  let bitsValue = 0;
  bitsValue |= read(body[0], 0o400) | (("xst".includes(body[2]) ? 0o100 : 0));
  bitsValue |= read(body[1], 0o200);
  bitsValue |= read(body[3], 0o040) | (("xst".includes(body[5]) ? 0o010 : 0));
  bitsValue |= read(body[4], 0o020);
  bitsValue |= read(body[6], 0o004) | (("xtT".includes(body[8]) ? 0o001 : 0));
  bitsValue |= read(body[7], 0o002);
  if (body[2] === "s" || body[2] === "S") {
    bitsValue |= 0o4000;
  }
  if (body[5] === "s" || body[5] === "S") {
    bitsValue |= 0o2000;
  }
  if (body[8] === "t" || body[8] === "T") {
    bitsValue |= 0o1000;
  }
  return bitsValue;
}

/** 格式化成 3 或 4 位八进制。 */
function formatOctal(value: number) {
  const bitsValue = Number(value) & 0o7777;
  if (bitsValue > 0o777) {
    return bitsValue.toString(8).padStart(4, "0");
  }
  return bitsValue.toString(8).padStart(3, "0");
}

/** 把权限位格式化成 rwx 字符串，便于对照八进制。 */
function formatSymbolic(value: number) {
  const bitsValue = Number(value) & 0o7777;
  const triple = (shift: number, special: number, onChar: string, offChar: string) => {
    const read = bitsValue & (0o4 << shift) ? "r" : "-";
    const write = bitsValue & (0o2 << shift) ? "w" : "-";
    const exec = Boolean(bitsValue & (0o1 << shift));
    let flag = exec ? "x" : "-";
    if (bitsValue & special) {
      flag = exec ? onChar : offChar;
    }
    return `${read}${write}${flag}`;
  };
  return `${triple(6, 0o4000, "s", "S")}${triple(3, 0o2000, "s", "S")}${triple(0, 0o1000, "t", "T")}`;
}

/** Esc 关闭权限面板。 */
function onKey(event: KeyboardEvent) {
  if (!props.open || event.key !== "Escape") {
    return;
  }
  event.preventDefault();
  emit("close");
}

onMounted(() => window.addEventListener("keydown", onKey));
onUnmounted(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <!-- 可视化分配读/写/执行，八进制与勾选双向同步 -->
  <div v-if="open" class="mask" @click="emit('close')">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ t("sftp.permissions") }}</strong>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="emit('close')">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <div class="meta">
        <span class="badge">
          <UiIcon :icon="hasDir ? Folder : File" :size="16" />
        </span>
        <div class="meta-text">
          <p class="target">{{ count > 1 ? t("sftp.permMulti", { count: String(count) }) : name }}</p>
          <p class="path">{{ path }}</p>
        </div>
      </div>
      <!-- 权限矩阵：自定义勾选，三列与表头对齐 -->
      <div class="matrix">
        <div class="matrix-line head">
          <span></span>
          <span>{{ t("sftp.permRead") }}</span>
          <span>{{ t("sftp.permWrite") }}</span>
          <span>{{ t("sftp.permExec") }}</span>
        </div>
        <div v-for="row in rows" :key="row.id" class="matrix-line">
          <span class="who">{{ row.label }}</span>
          <label class="cell">
            <input type="checkbox" :checked="hasBit(row.shift, 4)" @change="toggleBit(row.shift, 4)" />
            <i />
          </label>
          <label class="cell">
            <input type="checkbox" :checked="hasBit(row.shift, 2)" @change="toggleBit(row.shift, 2)" />
            <i />
          </label>
          <label class="cell">
            <input type="checkbox" :checked="hasBit(row.shift, 1)" @change="toggleBit(row.shift, 1)" />
            <i />
          </label>
        </div>
      </div>
      <div class="special">
        <label :class="{ on: (bits & 0o4000) !== 0 }">
          <input type="checkbox" :checked="(bits & 0o4000) !== 0" @change="toggleSpecial(0o4000)" />
          <span>{{ t("sftp.permSetuid") }}</span>
        </label>
        <label :class="{ on: (bits & 0o2000) !== 0 }">
          <input type="checkbox" :checked="(bits & 0o2000) !== 0" @change="toggleSpecial(0o2000)" />
          <span>{{ t("sftp.permSetgid") }}</span>
        </label>
        <label :class="{ on: (bits & 0o1000) !== 0 }">
          <input type="checkbox" :checked="(bits & 0o1000) !== 0" @change="toggleSpecial(0o1000)" />
          <span>{{ t("sftp.permSticky") }}</span>
        </label>
      </div>
      <div class="extra">
        <label class="octal">
          <span>{{ t("sftp.permOctal") }}</span>
          <UiInput :model-value="octal" @update:model-value="onOctal" />
          <code>{{ symbolic }}</code>
        </label>
        <label v-if="hasDir" class="recursive">
          <input v-model="recursive" type="checkbox" />
          <i />
          <span>{{ t("sftp.permRecursive") }}</span>
        </label>
      </div>
      <footer>
        <UiButton :disabled="applying" @click="emit('close')">{{ t("dialog.cancel") }}</UiButton>
        <UiButton variant="primary" :disabled="applying" @click="apply">{{ t("sftp.permApply") }}</UiButton>
      </footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 68;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(392px, calc(100% - 48px));
  display: grid;
  gap: 16px;
  padding: 18px 18px 16px;
  border: 1px solid var(--border);
  border-radius: 18px;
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
  letter-spacing: 0.01em;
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
.meta {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.badge {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 10px;
  background: var(--bg-muted);
  color: var(--text);
}
.meta-text {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.target,
.path {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.target {
  font-size: 14px;
  font-weight: 600;
}
.path {
  color: var(--text-muted);
  font-size: 12px;
}
.matrix {
  display: grid;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--bg);
}
.matrix-line {
  display: grid;
  grid-template-columns: minmax(76px, 1fr) 68px 68px 76px;
  align-items: center;
  min-height: 38px;
  padding: 0 8px;
}
.matrix-line + .matrix-line {
  border-top: 1px solid var(--border);
}
.matrix-line.head {
  min-height: 32px;
  color: var(--text-muted);
  font-size: 12px;
  background: color-mix(in srgb, var(--bg-muted) 70%, var(--bg));
}
.matrix-line.head span:not(:first-child),
.cell {
  display: grid;
  place-items: center;
}
.who {
  padding-left: 6px;
  font-size: 13px;
}
.cell,
.recursive {
  cursor: pointer;
}
.cell {
  position: relative;
  height: 38px;
}
.cell input,
.recursive input,
.special input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}
.cell i,
.recursive i {
  width: 16px;
  height: 16px;
  display: grid;
  place-items: center;
  border: 1.5px solid color-mix(in srgb, var(--text-muted) 45%, var(--border));
  border-radius: 5px;
  background: var(--bg-elevated);
}
.cell input:checked + i,
.recursive input:checked + i {
  border-color: var(--accent);
  background: var(--accent);
}
.cell input:checked + i::after,
.recursive input:checked + i::after {
  content: "";
  width: 4px;
  height: 8px;
  margin-top: -1px;
  border: solid var(--accent-text);
  border-width: 0 1.5px 1.5px 0;
  transform: rotate(45deg);
}
.cell input:focus-visible + i,
.recursive input:focus-visible + i {
  box-shadow: var(--focus);
}
.special {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}
.special label {
  position: relative;
  display: grid;
  place-items: center;
  min-height: 32px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg);
  color: var(--text-muted);
  font-size: 12px;
  cursor: pointer;
}
.special label.on {
  border-color: var(--accent);
  background: var(--accent);
  color: var(--accent-text);
}
.extra {
  display: grid;
  gap: 10px;
}
.octal,
.recursive {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.octal span {
  flex: none;
  color: var(--text-muted);
}
.octal :deep(.ui-input) {
  width: 72px;
  height: 30px;
  text-align: center;
  font-variant-numeric: tabular-nums;
  background: var(--bg);
}
.octal code {
  color: var(--text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  letter-spacing: 0.04em;
}
.recursive {
  position: relative;
  min-height: 32px;
  color: var(--text);
}
footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
