import { onMounted, onUnmounted } from "vue";
import { i18n } from "@/i18n";
import { openSettingsWindow } from "@/services/dialog";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

/** 注册全局快捷键。 */
export function useShortcuts() {
  const win = useWindowStore();
  const settings = useSettingsStore();

  function onKey(event: KeyboardEvent) {
    const panel = new URLSearchParams(window.location.search).get("panel");
    if (panel === "dialog" || panel === "sftp") {
      return;
    }
    const meta = event.ctrlKey || event.metaKey;
    if (!meta) {
      return;
    }
    if (win.workspace && event.key === "1") {
      event.preventDefault();
      win.openKind("vaults", i18n.global.t("tab.hosts"));
    } else if (win.workspace && event.key === "2") {
      event.preventDefault();
      win.openKind("sftp", i18n.global.t("tab.sftp"));
    } else if (win.workspace && event.key === "3") {
      event.preventDefault();
      win.openKind("snippets", i18n.global.t("tab.snippets"));
    } else if (win.workspace && event.key === ",") {
      event.preventDefault();
      void openSettingsWindow();
    } else if (win.workspace && event.key.toLowerCase() === "k") {
      event.preventDefault();
      win.openNewTab();
    } else if (event.key === "=" || event.key === "+") {
      event.preventDefault();
      void settings.bumpFontSize(1);
    } else if (event.key === "-" || event.key === "_") {
      event.preventDefault();
      void settings.bumpFontSize(-1);
    } else if (event.key === "0") {
      event.preventDefault();
      void settings.save({ ...settings.values, terminal_font_size: 13 });
    }
  }

  onMounted(() => window.addEventListener("keydown", onKey, true));
  onUnmounted(() => window.removeEventListener("keydown", onKey, true));
}
