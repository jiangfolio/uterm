<script setup lang="ts">
defineProps({
  variant: { type: String, default: "default" },
  disabled: { type: Boolean, default: false },
  icon: { type: Boolean, default: false },
});
</script>

<template>
  <button class="ui-btn" :class="[variant, { icon }]" :disabled="disabled" type="button">
    <slot />
  </button>
</template>

<style scoped lang="scss">
.ui-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  color: var(--text);
  border-radius: $radius-sm;
  padding: 6px 12px;
  min-height: 32px;
  white-space: nowrap;
  box-shadow: 0 1px 0 rgba(255, 255, 255, 0.04);
}
.ui-btn:hover:not(:disabled) {
  background: var(--bg-hover);
  border-color: color-mix(in srgb, var(--accent) 35%, var(--border));
}
.ui-btn:active:not(:disabled) {
  background: var(--bg-press);
}
.ui-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}
.ui-btn.primary:hover:not(:disabled) {
  background: var(--accent-hover);
  border-color: var(--accent-hover);
}
.ui-btn.primary:active:not(:disabled) {
  background: var(--accent-press);
  border-color: var(--accent-press);
}
.ui-btn.danger {
  color: var(--danger);
}
.ui-btn.danger:hover:not(:disabled) {
  background: color-mix(in srgb, var(--danger) 12%, var(--bg-elevated));
  border-color: var(--danger);
}
.ui-btn.icon {
  width: 32px;
  height: 32px;
  min-width: 32px;
  min-height: 32px;
  padding: 0;
  flex-shrink: 0;
}
.ui-btn:disabled {
  opacity: 0.5;
  cursor: default;
  transform: none;
}
</style>
