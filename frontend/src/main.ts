import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { i18n } from "./i18n";
import { loadPrefs } from "./services/prefs";
import "./styles/index.scss";

const panel = new URLSearchParams(window.location.search).get("panel") || "";
const background = panel ? "#f4f4f5" : "#f4f4f5";
document.documentElement.style.background = background;
document.body.style.background = background;

/** 先从 SQLite 恢复界面偏好，再挂载页面，避免组件读到空值。 */
async function start() {
  // 1. 等后端就绪后加载个人目录数据库中的界面偏好
  // 2. 创建应用并挂载
  await loadPrefs();
  const app = createApp(App);
  app.use(createPinia());
  app.use(i18n);
  app.mount("#app");
}

void start();
