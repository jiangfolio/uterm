<script setup lang="ts">
defineProps({
  icon: { type: [Object, Function], required: true },
  size: { type: Number, default: 16 },
});
</script>

<template>
  <component class="ui-icon" :is="icon" :size="size" :stroke-width="1.8" aria-hidden="true" />
</template>

<style scoped>
.ui-icon {
  flex-shrink: 0;
  width: v-bind(size + "px");
  height: v-bind(size + "px");
}
</style>
