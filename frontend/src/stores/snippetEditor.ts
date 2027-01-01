import { defineStore } from "pinia";

/** 当前窗口内的脚本片段编辑，不再另开系统弹窗。 */
export const useSnippetEditorStore = defineStore("snippetEditor", {
  state: () => ({
    open: false,
    title: "",
    snippet: {} as any,
    seq: 0,
    resolve: null as null | ((ok: boolean) => void),
  }),
  actions: {
    /** 打开编辑层并等待结果；若已有未完成编辑，先按取消结束。 */
    show(snippet: any, title: string) {
      // 1. 若已有未完成编辑，先按取消结束，避免两次编辑串在一起
      // 2. 写入标题和片段数据后打开编辑层
      // 3. 返回 Promise，等用户保存或取消
      this.finish(false);
      this.title = String(title || "");
      this.snippet = snippet && typeof snippet === "object" ? { ...snippet } : {};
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
      this.snippet = {};
      resolve?.(Boolean(ok));
    },
  },
});
