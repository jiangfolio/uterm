import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { i18n } from "./i18n";
import "./styles/index.scss";

const panel = new URLSearchParams(window.location.search).get("panel") || "";
const background = panel ? "#f4f4f5" : "#f4f4f5";
document.documentElement.style.background = background;
document.body.style.background = background;

const app = createApp(App);
app.use(createPinia());
app.use(i18n);
app.mount("#app");
