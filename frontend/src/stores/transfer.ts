import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";
import { sftpApi } from "@/services/api";
import { conflictDialog } from "@/services/dialog";
import { translateError } from "@/services/errors";
import { i18n } from "@/i18n";
import { useWindowStore } from "@/stores/window";

let listening = false;
let resolvingConflict = "";

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

/** 传输中心：任务列表和弹层开关。 */
export const useTransferStore = defineStore("transfer", {
  state: () => ({
    open: false,
    jobs: [] as any[],
  }),
  getters: {
    activeCount(state) {
      return state.jobs.filter((item) => item.status === "running" || item.status === "paused" || item.status === "conflict").length;
    },
    paused(state) {
      return state.jobs.some((item) => item.status === "paused" || item.status === "waiting");
    },
    /** 仍在排队或传输中的任务，供收起后的状态栏汇总进度。 */
    liveJobs(state) {
      return state.jobs.filter((item) =>
        item.status === "pending" || item.status === "running" || item.status === "paused" || item.status === "waiting" || item.status === "conflict",
      );
    },
    conflictJob(state) {
      return state.jobs.find((item) => item.status === "conflict") || null;
    },
    verifying(): boolean {
      return this.liveJobs.some((item: any) => item.phase === "verify");
    },
    livePercent(): number {
      const jobs = this.liveJobs;
      if (!jobs.length) {
        return 0;
      }
      let written = 0;
      let total = 0;
      for (const item of jobs) {
        written += Number(item.written) || 0;
        total += Number(item.total) || 0;
      }
      if (total <= 0) {
        return 0;
      }
      return Math.max(0, Math.min(100, Math.round((written * 100) / total)));
    },
  },
  actions: {
    /** 打开传输中心并拉取最新任务。 */
    async show() {
      this.open = true;
      await this.load();
    },
    /** 关闭传输中心。 */
    hide() {
      this.open = false;
    },
    /** 从后端同步任务列表。 */
    async load() {
      try {
        this.jobs = ((await sftpApi.ListTransfers()) || []) as any[];
        void this.promptConflict();
      } catch (err: any) {
        console.error(err?.message || "加载传输任务失败");
      }
    },
    /** 订阅后端任务变更，整个窗口只挂一次。 */
    listen() {
      if (listening) {
        return;
      }
      listening = true;
      Events.On("sftp:transfer", (ev: any) => {
        const data = eventData(ev);
        this.jobs = Array.isArray(data) ? data : Array.isArray(ev) ? ev : [];
        void this.promptConflict();
      });
      void this.load();
    },
    /** 任务进入同名冲突时弹出覆盖/跳过/取消，不依赖传输中心是否打开。 */
    async promptConflict() {
      // 1. 没有冲突任务或已有弹窗时直接返回
      // 2. 询问覆盖、跳过或取消，必要时应用到同批次后续冲突
      // 3. 把选择回传后端；弹窗失败则取消该任务，避免一直卡住
      const job = this.conflictJob;
      if (!job?.id || resolvingConflict === job.id) {
        return;
      }
      resolvingConflict = job.id;
      const win = useWindowStore();
      try {
        const name = String(job.conflict_path || job.name || "");
        const result = await conflictDialog(
          String(i18n.global.t("sftp.conflictTitle")),
          String(i18n.global.t("sftp.conflictConfirm", { name })),
        );
        const action = String(result?.action || "cancel");
        await sftpApi.ResolveTransferConflict(job.id, action, Boolean(result?.apply_all));
      } catch (err: any) {
        win.showToast(translateError(err?.message, String(i18n.global.t("sftp.actionFailed"))));
        await sftpApi.ResolveTransferConflict(job.id, "cancel", false);
      } finally {
        resolvingConflict = "";
        if (this.conflictJob?.id && this.conflictJob.id !== job.id) {
          void this.promptConflict();
        }
      }
    },
  },
});
