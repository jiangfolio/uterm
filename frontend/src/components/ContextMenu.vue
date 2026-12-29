<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch } from "vue";

const props = defineProps({
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  items: { type: Array, default: () => [] },
});
const emit = defineEmits(["select", "close"]);
const menuEl = ref<HTMLElement | null>(null);
const pos = ref({ left: props.x, top: props.y });

/** 把菜单限制在窗口可视区内，底部不够时向上展开。 */
function placeMenu() {
  // 1. 先按点击位置放置
  // 2. 测量菜单尺寸
  // 3. 超出右/下边缘时回退或上翻，避免被窗口裁切
  const pad = 8;
  const el = menuEl.value;
  const width = el?.offsetWidth || 180;
  const height = el?.offsetHeight || 0;
  let left = props.x;
  let top = props.y;
  if (left + width + pad > window.innerWidth) {
    left = Math.max(pad, window.innerWidth - width - pad);
  }
  if (top + height + pad > window.innerHeight) {
    top = Math.max(pad, props.y - height);
  }
  if (top + height + pad > window.innerHeight) {
    top = Math.max(pad, window.innerHeight - height - pad);
  }
  pos.value = { left, top };
}

onMounted(async () => {
  await nextTick();
  placeMenu();
  window.addEventListener("resize", placeMenu);
});
onUnmounted(() => {
  window.removeEventListener("resize", placeMenu);
});
watch(
  () => [props.x, props.y, props.items],
  async () => {
    await nextTick();
    placeMenu();
  },
);
</script>

<template>
  <Teleport to="body">
    <div class="menu-mask" @mousedown="emit('close')" @contextmenu.prevent="emit('close')">
      <ul
        ref="menuEl"
        class="menu"
        :style="{ left: pos.left + 'px', top: pos.top + 'px' }"
        @mousedown.stop
      >
        <li
          v-for="item in items as any[]"
          :key="item.id"
          :class="{ danger: item.danger }"
          @click="emit('select', item.id)"
        >
          {{ item.label }}
        </li>
      </ul>
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.menu-mask {
  position: fixed;
  inset: 0;
  z-index: 50;
}
.menu {
  position: fixed;
  min-width: 180px;
  max-height: calc(100vh - 16px);
  overflow: auto;
  margin: 0;
  padding: 6px;
  list-style: none;
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  border-radius: $radius-md;
  box-shadow: var(--shadow);
}
.menu li {
  padding: 8px 10px;
  border-radius: $radius-sm;
}
.menu li:hover {
  background: var(--bg-hover);
}
.menu li:active {
  background: var(--bg-press);
}
.menu li.danger {
  color: var(--danger);
}
</style>
