import { defineStore } from "pinia";
import { settingsApi } from "@/services/api";
import { applyLocale } from "@/i18n";
import type { SettingsValues } from "@/types/models";

const fallback: SettingsValues = {
  theme: "light",
  language: "auto",
  terminal_font_size: 13,
  terminal_font: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
  editor_font_size: 13,
  editor_font: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
  editor_theme: "dark",
  editor_wrap: false,
  sftp_show_hidden: false,
  confirm_close: true,
};

let mediaQuery: MediaQueryList | null = null;

/** 全局设置、主题与语言。 */
export const useSettingsStore = defineStore("settings", {
  state: () => ({
    values: { ...fallback } as SettingsValues,
    loaded: false,
    resolvedTheme: "light" as "light" | "dark",
  }),
  actions: {
    /** 拉取配置并应用主题、语言。 */
    async load() {
      this.values = { ...fallback, ...((await settingsApi.Get()) as SettingsValues) };
      this.values.terminal_font_size = this.clampFontSize(this.values.terminal_font_size);
      this.values.editor_font_size = this.clampFontSize(this.values.editor_font_size);
      if (!this.values.editor_font) {
        this.values.editor_font = fallback.editor_font;
      }
      if (this.values.editor_theme !== "light" && this.values.editor_theme !== "dark" && this.values.editor_theme !== "auto") {
        this.values.editor_theme = "dark";
      }
      this.loaded = true;
      this.applyAppearance();
      this.bindSystemTheme();
    },
    /** 把终端字号限制在可用区间。 */
    clampFontSize(size: number) {
      const next = Number(size);
      if (!Number.isFinite(next)) {
        return 13;
      }
      return Math.min(28, Math.max(10, Math.round(next)));
    },
    /** 保存配置。 */
    async save(values: SettingsValues) {
      const payload = {
        ...values,
        terminal_font_size: this.clampFontSize(values.terminal_font_size),
        editor_font_size: this.clampFontSize(values.editor_font_size),
        editor_font: String(values.editor_font || fallback.editor_font),
        editor_theme: values.editor_theme === "light" || values.editor_theme === "auto" ? values.editor_theme : "dark",
        editor_wrap: Boolean(values.editor_wrap),
      };
      this.values = { ...fallback, ...((await settingsApi.Save(payload)) as SettingsValues) };
      this.applyAppearance();
    },
    /** 按步进调整终端字号并保存。 */
    async bumpFontSize(delta: number) {
      const next = this.clampFontSize(Number(this.values.terminal_font_size || 13) + delta);
      await this.save({ ...this.values, terminal_font_size: next });
    },
    /** 仅预览外观，不落盘。 */
    preview(partial: Partial<SettingsValues>) {
      this.values = { ...this.values, ...partial };
      this.applyAppearance();
    },
    /** 应用主题和语言。 */
    applyAppearance() {
      this.applyTheme();
      applyLocale(this.values.language || "auto");
    },
    /** 按黑白浅色主题应用外观。 */
    applyTheme() {
      this.resolvedTheme = "light";
      document.documentElement.setAttribute("data-theme", "light");
    },
    /** 系统配色变化时，auto 主题跟随刷新。 */
    bindSystemTheme() {
      if (mediaQuery) {
        return;
      }
      mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
      mediaQuery.addEventListener("change", () => {
        if ((this.values.theme || "auto") === "auto") {
          this.applyTheme();
        }
      });
    },
    /** 在浅色和深色之间快速切换。 */
    async cycleTheme() {
      const current = document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
      await this.save({ ...this.values, theme: current === "dark" ? "light" : "dark" });
    },
  },
});
