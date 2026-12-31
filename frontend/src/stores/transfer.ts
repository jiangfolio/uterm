import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";
import { sftpApi } from "@/services/api";

let listening = false;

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
      return state.jobs.filter((item) => item.status === "running" || item.status === "paused").length;
    },
    paused(state) {
      return state.jobs.some((item) => item.status === "paused" || item.status === "waiting");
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
        this.jobs = Array.isArray(data) ? data : [];
      });
      void this.load();
    },
  },
});
