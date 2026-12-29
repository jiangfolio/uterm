import { createI18n } from "vue-i18n";
import zhCN from "@/locales/zh-CN";
import en from "@/locales/en";

/** 解析最终语言：auto 时跟随系统。 */
export function resolveLocale(language: string) {
  if (language === "zh-CN" || language === "en") {
    return language;
  }
  const nav = (navigator.language || "zh-CN").toLowerCase();
  return nav.startsWith("zh") ? "zh-CN" : "en";
}

export const i18n = createI18n({
  legacy: false,
  locale: resolveLocale("auto"),
  fallbackLocale: "en",
  messages: {
    "zh-CN": zhCN,
    en,
  },
});

/** 切换界面语言。 */
export function applyLocale(language: string) {
  i18n.global.locale.value = resolveLocale(language);
}
