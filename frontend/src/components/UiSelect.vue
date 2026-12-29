<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Check, ChevronDown } from "@lucide/vue";
import UiIcon from "@/components/UiIcon.vue";

const props = defineProps({
  modelValue: { type: [String, Number], default: "" },
  options: { type: Array, default: () => [] },
  placeholder: { type: String, default: "" },
  disabled: { type: Boolean, default: false },
});
const emit = defineEmits(["update:modelValue"]);
const open = ref(false);
const rootEl = ref<HTMLElement | null>(null);
const menuStyle = ref<Record<string, string>>({});

const selected = computed(() =>
  (props.options as any[]).find((item) => String(item.value) === String(props.modelValue)),
);

function placeMenu() {
  const box = rootEl.value?.getBoundingClientRect();
  if (!box) {
    return;
  }
  const spaceBelow = window.innerHeight - box.bottom;
  const openUp = spaceBelow < 180 && box.top > spaceBelow;
  menuStyle.value = {
    position: "fixed",
    left: `${box.left}px`,
    width: `${box.width}px`,
    top: openUp ? "auto" : `${box.bottom + 6}px`,
    bottom: openUp ? `${window.innerHeight - box.top + 6}px` : "auto",
    zIndex: "80",
  };
}

function toggle() {
  if (props.disabled) {
    return;
  }
  open.value = !open.value;
  if (open.value) {
    placeMenu();
  }
}

function pick(item: any) {
  emit("update:modelValue", item.value);
  open.value = false;
}

function onDocPointer(event: PointerEvent) {
  if (!open.value) {
    return;
  }
  const target = event.target as Node | null;
  if (target && rootEl.value?.contains(target)) {
    return;
  }
  open.value = false;
}

onMounted(() => {
  window.addEventListener("pointerdown", onDocPointer, true);
  window.addEventListener("resize", placeMenu);
});
onUnmounted(() => {
  window.removeEventListener("pointerdown", onDocPointer, true);
  window.removeEventListener("resize", placeMenu);
});
</script>

<template>
  <div ref="rootEl" class="ui-select" :class="{ open, disabled }">
    <button class="ui-select-trigger" type="button" :disabled="disabled" @click="toggle">
      <span :class="{ placeholder: !selected }">{{ selected?.label || placeholder }}</span>
      <UiIcon :icon="ChevronDown" :size="15" />
    </button>
    <ul v-if="open" class="ui-select-menu" :style="menuStyle">
      <li
        v-for="item in options as any[]"
        :key="String(item.value)"
        :class="{ active: String(item.value) === String(modelValue) }"
        @click="pick(item)"
      >
        <span>{{ item.label }}</span>
        <UiIcon v-if="String(item.value) === String(modelValue)" :icon="Check" :size="14" />
      </li>
    </ul>
  </div>
</template>

<style scoped lang="scss">
.ui-select {
  position: relative;
  width: 100%;
}
.ui-select-trigger {
  width: 100%;
  min-height: 36px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  color: var(--text);
  border-radius: $radius-sm;
  padding: 8px 10px;
  text-align: left;
}
.ui-select-trigger:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
  background: var(--bg-hover);
}
.ui-select.open .ui-select-trigger,
.ui-select-trigger:focus-visible {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
.ui-select-trigger span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.placeholder {
  color: var(--text-muted);
}
.ui-select-menu {
  position: fixed;
  z-index: 80;
  margin: 0;
  padding: 6px;
  list-style: none;
  max-height: 220px;
  overflow: auto;
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  border-radius: $radius-md;
  box-shadow: var(--shadow);
}
.ui-select-menu li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-radius: $radius-sm;
  cursor: pointer;
}
.ui-select-menu li:hover {
  background: var(--bg-hover);
}
.ui-select-menu li:active {
  background: var(--bg-press);
}
.ui-select-menu li.active {
  background: var(--bg-active);
  color: var(--accent);
}
.disabled {
  opacity: 0.55;
}
</style>
