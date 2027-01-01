<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { renderMarkdown, sanitizeMermaidSvg } from "@/modules/agent/markdown";

const props = defineProps({
  source: { type: String, default: "" },
  live: { type: Boolean, default: false },
});

const { t } = useI18n();
const rootEl = ref<HTMLElement | null>(null);
const html = ref("");
let renderSeq = 0;
let mermaidReady: Promise<any> | null = null;
let diagramSeq = 0;

/** 按需加载 Mermaid，避免首屏打进整包图引擎。 */
async function loadMermaid() {
  if (!mermaidReady) {
    mermaidReady = import("mermaid").then((mod) => {
      const mermaid = mod.default;
      mermaid.initialize({
        startOnLoad: false,
        securityLevel: "strict",
        theme: "neutral",
        fontFamily: "inherit",
      });
      return mermaid;
    });
  }
  return mermaidReady;
}

/** 把占位代码块换成图；失败时保留源码并标出错误。 */
async function hydrateMermaid() {
  // 1. 流式输出未完成时只显示源码，避免半截语法反复报错
  // 2. 找出当前正文里的 Mermaid 占位
  // 3. 逐个渲染并消毒 SVG；失败则留下源码
  const seq = ++renderSeq;
  await nextTick();
  const root = rootEl.value;
  if (!root || seq !== renderSeq) {
    return;
  }
  const blocks = Array.from(root.querySelectorAll(".md-mermaid"));
  if (!blocks.length || props.live) {
    return;
  }
  const mermaid = await loadMermaid();
  if (seq !== renderSeq) {
    return;
  }
  for (const block of blocks) {
    if (seq !== renderSeq) {
      return;
    }
    const source = String(block.querySelector(".md-mermaid-src")?.textContent || "").trim();
    if (!source) {
      continue;
    }
    const id = `uterm-mmd-${++diagramSeq}`;
    try {
      await mermaid.parse(source);
      const result = await mermaid.render(id, source);
      if (seq !== renderSeq) {
        return;
      }
      const svg = sanitizeMermaidSvg(result?.svg || "");
      if (!svg) {
        throw new Error("empty svg");
      }
      block.innerHTML = svg;
      block.classList.add("ready");
      block.classList.remove("failed");
    } catch (err: any) {
      if (seq !== renderSeq) {
        return;
      }
      block.classList.add("failed");
      block.classList.remove("ready");
      const hint = document.createElement("p");
      hint.className = "md-mermaid-error";
      hint.textContent = err?.message || t("agent.mermaidFailed");
      if (!block.querySelector(".md-mermaid-error")) {
        block.appendChild(hint);
      }
    }
  }
}

function refresh() {
  html.value = renderMarkdown(props.source);
  void hydrateMermaid();
}

watch(
  () => [props.source, props.live],
  () => {
    refresh();
  },
);

onMounted(() => {
  refresh();
});
</script>

<template>
  <!-- 助手 Markdown：流式阶段保留图源码，完成后渲染 Mermaid -->
  <div ref="rootEl" class="md-body" v-html="html" />
</template>

<style scoped lang="scss">
.md-body {
  min-width: 0;
  user-select: text;
  -webkit-user-select: text;
}
.md-body :deep(.md-mermaid) {
  margin: 8px 0 10px;
  padding: 8px;
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: $radius-sm;
  background: var(--bg);
}
.md-body :deep(.md-mermaid.ready) {
  background: var(--bg-muted);
}
.md-body :deep(.md-mermaid svg) {
  display: block;
  max-width: 100%;
  height: auto;
}
.md-body :deep(.md-mermaid-src) {
  margin: 0;
  padding: 0;
  background: transparent;
  white-space: pre;
  overflow-x: auto;
  font-size: 12px;
}
.md-body :deep(.md-mermaid.ready .md-mermaid-src) {
  display: none;
}
.md-body :deep(.md-mermaid-error) {
  margin: 8px 0 0;
  color: var(--danger);
  font-size: 12px;
}
</style>
