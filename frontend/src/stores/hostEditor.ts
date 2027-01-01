import { defineStore } from "pinia";

/** 当前窗口内的主机编辑，不再另开系统弹窗。 */
export const useHostEditorStore = defineStore("hostEditor", {
  state: () => ({
    open: false,
    title: "",
    host: {} as any,
    seq: 0,
    resolve: null as null | ((ok: boolean) => void),
  }),
  actions: {
    /** 打开编辑层并等待结果；若已有未完成编辑，先按取消结束。 */
    show(host: any, title: string) {
      // 1. 若已有未完成编辑，先按取消结束，避免两次编辑串在一起
      // 2. 写入标题和主机数据后打开编辑层
      // 3. 返回 Promise，等用户保存或取消
      this.finish(false);
      this.title = String(title || "");
      this.host = host && typeof host === "object" ? { ...host } : {};
      this.seq += 1;
      this.open = true;
      return new Promise<boolean>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 关闭编辑层并把结果交回调用方。 */
    close(ok: boolean) {
      this.finish(Boolean(ok));
    },
    /** 结束等待并关闭编辑层。 */
    finish(ok: boolean) {
      const resolve = this.resolve;
      this.open = false;
      this.resolve = null;
      this.host = {};
      resolve?.(Boolean(ok));
    },
  },
});
