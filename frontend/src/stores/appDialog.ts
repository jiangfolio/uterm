import { defineStore } from "pinia";

/** 当前窗口内的输入/确认框，不再另开系统弹窗。 */
export const useAppDialogStore = defineStore("appDialog", {
  state: () => ({
    open: false,
    kind: "prompt" as "prompt" | "confirm",
    title: "",
    message: "",
    value: "",
    danger: false,
    resolve: null as null | ((result: any) => void),
  }),
  actions: {
    /** 打开输入框并等待结果；取消时返回 null。 */
    prompt(title: string, value = "") {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 写入标题和默认值后打开输入框
      // 3. 返回 Promise，等用户确认或取消
      this.finish(null);
      this.kind = "prompt";
      this.title = title;
      this.message = "";
      this.value = String(value || "");
      this.danger = false;
      this.open = true;
      return new Promise<string | null>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 打开确认框并等待结果。 */
    confirm(title: string, message: string, danger = false) {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 写入标题和说明后打开确认框
      // 3. 返回 Promise，确认 true，取消 false
      this.finish(false);
      this.kind = "confirm";
      this.title = title;
      this.message = message;
      this.value = "";
      this.danger = Boolean(danger);
      this.open = true;
      return new Promise<boolean>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 确认当前弹窗。 */
    accept() {
      if (this.kind === "prompt") {
        this.finish(String(this.value || ""));
        return;
      }
      this.finish(true);
    },
    /** 取消当前弹窗。 */
    cancel() {
      this.finish(this.kind === "prompt" ? null : false);
    },
    /** 结束等待并关闭弹窗。 */
    finish(result: any) {
      const resolve = this.resolve;
      this.open = false;
      this.resolve = null;
      resolve?.(result);
    },
  },
});
