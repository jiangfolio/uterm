import DOMPurify from "dompurify";
import hljs from "highlight.js/lib/core";
import accesslog from "highlight.js/lib/languages/accesslog";
import json from "highlight.js/lib/languages/json";

hljs.registerLanguage("json", json);
hljs.registerLanguage("accesslog", accesslog);

const ACCESS_LINE = /^\S+\s+\S+\s+\S+\s+\[/;
const DOCKER_TS = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)\s+/;
const LEVEL_RE = /\b(TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL|PANIC)\b/g;
const TIME_RE = /\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b/g;
const HTTP_RE = /"([A-Z]+)\s+([^"]+)\s+HTTP\/[\d.]+"\s+(\d{3})/g;

/** 转义日志原文，避免高亮 HTML 注入。 */
function escapeHtml(text: string) {
  return String(text || "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

/** 清洗高亮结果，只保留 span 标记。 */
function sanitize(html: string) {
  return DOMPurify.sanitize(html, { ALLOWED_TAGS: ["span"], ALLOWED_ATTR: ["class"] });
}

/** 按行识别访问日志、JSON 或普通文本并上色。 */
function highlightBody(text: string) {
  const trimmed = text.trim();
  // 1. JSON 行整行按 JSON 高亮
  if ((trimmed.startsWith("{") && trimmed.endsWith("}")) || (trimmed.startsWith("[") && trimmed.endsWith("]"))) {
    try {
      return hljs.highlight(text, { language: "json" }).value;
    } catch {
      return escapeHtml(text);
    }
  }
  // 2. 常见 access log 走 highlight.js
  if (ACCESS_LINE.test(trimmed)) {
    try {
      return hljs.highlight(text, { language: "accesslog" }).value;
    } catch {
      return escapeHtml(text);
    }
  }
  // 3. 普通日志补时间、级别和 HTTP 状态色
  let html = escapeHtml(text);
  html = html.replace(TIME_RE, (item) => `<span class="log-time">${item}</span>`);
  html = html.replace(LEVEL_RE, (item) => `<span class="log-level log-${item.toLowerCase()}">${item}</span>`);
  html = html.replace(HTTP_RE, (_all, method, path, status) => {
    const code = Number(status);
    const tone = code >= 500 ? "log-5xx" : code >= 400 ? "log-4xx" : "log-2xx";
    return `"<span class="log-method">${method}</span> <span class="log-path">${path}</span> HTTP" <span class="${tone}">${status}</span>`;
  });
  return html;
}

/** 先拆出 Docker 时间戳前缀，再高亮正文。 */
function highlightLine(line: string) {
  const text = String(line || "");
  if (!text) {
    return "";
  }
  const stamped = text.match(DOCKER_TS);
  if (!stamped) {
    return highlightBody(text);
  }
  return `<span class="log-time">${escapeHtml(stamped[1])}</span> ${highlightBody(text.slice(stamped[0].length))}`;
}

/** 把容器日志转成可展示的高亮 HTML。 */
export function highlightLogs(text: string) {
  return sanitize(String(text || "").split("\n").map(highlightLine).join("\n"));
}

/** 把 Inspect JSON 转成高亮 HTML。 */
export function highlightInspect(text: string) {
  const raw = String(text || "{}");
  try {
    return sanitize(hljs.highlight(raw, { language: "json" }).value);
  } catch {
    return sanitize(escapeHtml(raw));
  }
}
