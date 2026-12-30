import DOMPurify from "dompurify";
import hljs from "highlight.js/lib/core";
import bash from "highlight.js/lib/languages/bash";
import css from "highlight.js/lib/languages/css";
import dockerfile from "highlight.js/lib/languages/dockerfile";
import go from "highlight.js/lib/languages/go";
import javascript from "highlight.js/lib/languages/javascript";
import json from "highlight.js/lib/languages/json";
import markdown from "highlight.js/lib/languages/markdown";
import python from "highlight.js/lib/languages/python";
import sql from "highlight.js/lib/languages/sql";
import typescript from "highlight.js/lib/languages/typescript";
import xml from "highlight.js/lib/languages/xml";
import yaml from "highlight.js/lib/languages/yaml";
import MarkdownIt from "markdown-it";

hljs.registerLanguage("bash", bash);
hljs.registerLanguage("shell", bash);
hljs.registerLanguage("sh", bash);
hljs.registerLanguage("css", css);
hljs.registerLanguage("dockerfile", dockerfile);
hljs.registerLanguage("go", go);
hljs.registerLanguage("javascript", javascript);
hljs.registerLanguage("js", javascript);
hljs.registerLanguage("json", json);
hljs.registerLanguage("markdown", markdown);
hljs.registerLanguage("python", python);
hljs.registerLanguage("sql", sql);
hljs.registerLanguage("typescript", typescript);
hljs.registerLanguage("ts", typescript);
hljs.registerLanguage("xml", xml);
hljs.registerLanguage("html", xml);
hljs.registerLanguage("yaml", yaml);

const mermaidLang = /^(mermaid|mmd)$/i;
const mermaidHead =
  /^(?:flowchart|graph|sequenceDiagram|classDiagram|stateDiagram(?:-v2)?|erDiagram|journey|gantt|pie|mindmap|timeline|gitGraph|quadrantChart|sankey(?:-beta)?|xychart(?:-beta)?|block(?:-beta)?|packet(?:-beta)?|architecture(?:-beta)?|kanban|C4Context|C4Container|C4Component|C4Dynamic|requirementDiagram|zenuml)\b/i;

const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: true,
  highlight(code: string, lang: string) {
    if (lang && hljs.getLanguage(lang)) {
      return hljs.highlight(code, { language: lang }).value;
    }
    return "";
  },
});

const defaultFence = md.renderer.rules.fence?.bind(md.renderer.rules);

/** 判断代码块是否应按 Mermaid 图渲染。 */
export function isMermaidBlock(lang: string, code: string) {
  const name = String(lang || "")
    .trim()
    .split(/\s+/)[0];
  if (mermaidLang.test(name)) {
    return true;
  }
  if (name) {
    return false;
  }
  const first = String(code || "")
    .trim()
    .split("\n")[0]
    .trim();
  return mermaidHead.test(first);
}

// 表格外包一层滚动容器，窄对话区里列宽按内容展开，避免单元格被挤换行。
md.renderer.rules.table_open = function () {
  return '<div class="md-table"><table>\n';
};
md.renderer.rules.table_close = function () {
  return "</table></div>\n";
};

md.renderer.rules.fence = function (tokens, idx, options, env, self) {
  const token = tokens[idx];
  const lang = String(token.info || "");
  const code = String(token.content || "");
  if (isMermaidBlock(lang, code)) {
    const encoded = md.utils.escapeHtml(code.replace(/\n$/, ""));
    return `<div class="md-mermaid"><pre class="md-mermaid-src">${encoded}</pre></div>\n`;
  }
  if (defaultFence) {
    return defaultFence(tokens, idx, options, env, self);
  }
  return self.renderToken(tokens, idx, options);
};

/** 把助手 Markdown 转成已消毒的 HTML。 */
export function renderMarkdown(source: string) {
  // 1. 渲染 Markdown，表格带滚动外包，Mermaid 先落成源码占位
  // 2. 消毒 HTML，去掉脚本等危险标签
  const html = md.render(String(source || ""));
  return DOMPurify.sanitize(html);
}

/** 消毒 Mermaid 生成的 SVG，保留图中的文字节点。 */
export function sanitizeMermaidSvg(svg: string) {
  return DOMPurify.sanitize(String(svg || ""), {
    USE_PROFILES: { html: true, svg: true, svgFilters: true },
    ADD_TAGS: ["foreignObject"],
  });
}
