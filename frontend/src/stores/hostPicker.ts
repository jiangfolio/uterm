import { defineStore } from "pinia";

/** 当前窗口内的主机选择，不再另开系统弹窗。 */
export const useHostPickerStore = defineStore("hostPicker", {
  state: () => ({
    open: false,
    title: "",
    hosts: [] as any[],
    resolve: null as null | ((hostId: string) => void),
  }),
  actions: {
    /** 打开选择层并等待结果；若已有未完成的选择，先按取消结束。 */
    show(title: string, hosts: any[]) {
      // 1. 若已有未完成选择，先按取消结束，避免两次选择串在一起
      // 2. 写入标题和主机列表后打开选择层
      // 3. 返回 Promise，等用户点选或取消
      if (this.resolve) {
        this.resolve("");
      }
      this.title = title;
      this.hosts = Array.isArray(hosts) ? hosts : [];
      this.open = true;
      return new Promise<string>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 选中主机并关闭。 */
    choose(hostId: string) {
      // 1. 先取出等待中的回调，避免关闭过程中被再次触发
      // 2. 清空选择层状态
      // 3. 把主机 ID 交回调用方；取消时为空字符串
      const resolve = this.resolve;
      this.open = false;
      this.resolve = null;
      this.hosts = [];
      resolve?.(String(hostId || ""));
    },
    /** 取消选择。 */
    cancel() {
      this.choose("");
    },
  },
});
