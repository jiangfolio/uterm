import { defineStore } from "pinia";
import { Browser } from "@wailsio/runtime";
import { updateApi } from "@/services/api";
import { updateDialog } from "@/services/dialog";
import { i18n } from "@/i18n";
import { useAppDialogStore } from "@/stores/appDialog";
import { getPref, setPref } from "@/services/prefs";

const fallbackVersion = "0.1.4";
const skipKey = "uterm.update.skipped";
let checkTask: Promise<void> | null = null;

/** 读取用户已跳过的版本号。 */
function readSkippedVersion() {
  return String(getPref(skipKey) || "").trim();
}

/** 应用版本与 GitHub 最新正式版检查结果。 */
export const useUpdateStore = defineStore("update", {
  state: () => ({
    currentVersion: fallbackVersion,
    latestVersion: "",
    hasUpdate: false,
    releaseUrl: "https://github.com/jiangfolio/uterm/releases",
    checking: false,
    skippedVersion: readSkippedVersion(),
    prompting: false,
  }),
  actions: {
    /** 读取本地版本号，不访问网络。 */
    async loadVersion() {
      try {
        const version = String((await updateApi.GetVersion()) || "").trim();
        if (version) {
          this.currentVersion = version;
        }
      } catch (err: any) {
        console.error(err?.message || "读取版本失败");
      }
    },
    /** 向后端查询 GitHub 最新正式版；失败时保持无更新，不打断界面。 */
    async check() {
      // 1. 已有检查在进行时等待同一次结果，避免后到请求读到旧状态
      // 2. 写入当前版本、最新版本和是否需要提示
      // 3. 网络失败只记日志，不显示更新标记
      if (checkTask) {
        await checkTask;
        return;
      }
      this.checking = true;
      checkTask = (async () => {
        try {
          const status = (await updateApi.Check()) as any;
          const current = String(status?.current_version || "").trim();
          if (current) {
            this.currentVersion = current;
          }
          this.latestVersion = String(status?.latest_version || "").trim();
          this.hasUpdate = Boolean(status?.has_update);
          const url = String(status?.release_url || "").trim();
          if (url) {
            this.releaseUrl = url;
          }
        } catch (err: any) {
          console.error(err?.message || "检查更新失败");
        } finally {
          this.checking = false;
          checkTask = null;
        }
      })();
      await checkTask;
    },
    /** 记住用户跳过的版本，同一版本不再弹窗。 */
    skipLatest() {
      const version = String(this.latestVersion || "").trim();
      if (!version) {
        return;
      }
      this.skippedVersion = version;
      void setPref(skipKey, version);
    },
    /** 用系统浏览器打开最新发布页。 */
    openRelease() {
      const url = String(this.releaseUrl || "").trim() || "https://github.com/jiangfolio/uterm/releases";
      void Browser.OpenURL(url);
    },
    /** 有未跳过的新版本时弹窗，询问跳过或前往更新。 */
    async promptIfNeeded() {
      // 1. 没有新版本，或用户已跳过这一版，则不弹
      // 2. 其它确认框占用时先不抢，避免打断当前操作
      // 3. 前往更新打开发布页；跳过此版本会记住；关闭弹窗仅结束本次提示
      if (!this.hasUpdate || !this.latestVersion || this.latestVersion === this.skippedVersion) {
        return;
      }
      if (this.prompting || useAppDialogStore().open) {
        return;
      }
      this.prompting = true;
      try {
        const action = await updateDialog(
          i18n.global.t("about.updateTitle"),
          i18n.global.t("about.updateMessage", {
            current: this.currentVersion,
            version: this.latestVersion,
          }),
          {
            skip: i18n.global.t("about.skipThisVersion"),
            ok: i18n.global.t("about.goUpdate"),
          },
        );
        if (action === "update") {
          this.openRelease();
          return;
        }
        if (action === "skip") {
          this.skipLatest();
        }
      } finally {
        this.prompting = false;
      }
    },
  },
});
