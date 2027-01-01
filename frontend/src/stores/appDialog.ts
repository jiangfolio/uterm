import { defineStore } from "pinia";

/** 当前窗口内的输入/确认/冲突框，不再另开系统弹窗。 */
export const useAppDialogStore = defineStore("appDialog", {
  state: () => ({
    open: false,
    kind: "prompt" as "prompt" | "password" | "confirm" | "conflict" | "update",
    title: "",
    message: "",
    value: "",
    danger: false,
    applyAll: false,
    okText: "",
    cancelText: "",
    skipText: "",
    validate: null as any,
    resolve: null as null | ((result: any) => void),
  }),
  getters: {
    /** 输入框当前错误；空字符串表示可以通过。 */
    promptError(state) {
      if (state.kind !== "prompt") {
        return "";
      }
      const text = String(state.value || "").trim();
      if (!text) {
        return "";
      }
      if (typeof state.validate !== "function") {
        return "";
      }
      return String(state.validate(state.value) || "");
    },
  },
  actions: {
    /** 打开输入框并等待结果；取消时返回 null。 */
    prompt(title: string, value = "", validate: any = null) {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 写入标题、默认值和可选校验后打开输入框
      // 3. 返回 Promise，等用户确认或取消
      this.finish(null);
      this.kind = "prompt";
      this.title = title;
      this.message = "";
      this.value = String(value || "");
      this.danger = false;
      this.applyAll = false;
      this.okText = "";
      this.cancelText = "";
      this.skipText = "";
      this.validate = typeof validate === "function" ? validate : null;
      this.open = true;
      return new Promise<string | null>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 打开密码框并等待结果；取消时返回 null，关闭后立刻清掉输入。 */
    password(title: string, message = "") {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 写入标题和说明后打开密文输入框
      // 3. 返回 Promise，确认返回密码，取消返回 null
      this.finish(null);
      this.kind = "password";
      this.title = title;
      this.message = String(message || "");
      this.value = "";
      this.danger = false;
      this.applyAll = false;
      this.okText = "";
      this.cancelText = "";
      this.skipText = "";
      this.validate = null;
      this.open = true;
      return new Promise<string | null>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 打开确认框并等待结果。 */
    confirm(title: string, message: string, danger = false, labels: any = null) {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 写入标题和说明后打开确认框
      // 3. 返回 Promise，确认 true，取消 false
      this.finish(false);
      this.kind = "confirm";
      this.title = title;
      this.message = message;
      this.value = "";
      this.danger = Boolean(danger);
      this.applyAll = false;
      this.okText = String(labels?.ok || "");
      this.cancelText = String(labels?.cancel || "");
      this.skipText = "";
      this.validate = null;
      this.open = true;
      return new Promise<boolean>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 打开更新提示框，返回 skip / later / update。 */
    updatePrompt(title: string, message: string, labels: any = null) {
      // 1. 若已有未完成弹窗，先按稍后关闭结束
      // 2. 写入跳过和前往更新文案后打开更新框
      // 3. 返回用户选择：跳过此版本或前往更新；关闭弹窗视为稍后
      this.finish("later");
      this.kind = "update";
      this.title = title;
      this.message = message;
      this.value = "";
      this.danger = false;
      this.applyAll = false;
      this.okText = String(labels?.ok || "");
      this.cancelText = "";
      this.skipText = String(labels?.skip || "");
      this.validate = null;
      this.open = true;
      return new Promise<string>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 打开同名冲突框，返回覆盖/跳过/取消以及是否应用到其余冲突。 */
    conflict(title: string, message: string) {
      // 1. 若已有未完成弹窗，先按取消结束
      // 2. 打开三选一冲突框
      // 3. 取消时返回 cancel
      this.finish({ action: "cancel", apply_all: false });
      this.kind = "conflict";
      this.title = title;
      this.message = message;
      this.value = "";
      this.danger = false;
      this.applyAll = false;
      this.okText = "";
      this.cancelText = "";
      this.skipText = "";
      this.validate = null;
      this.open = true;
      return new Promise<any>((resolve) => {
        this.resolve = resolve;
      });
    },
    /** 确认当前弹窗。 */
    accept() {
      if (this.kind === "prompt") {
        const text = String(this.value || "").trim();
        if (!text || this.promptError) {
          return;
        }
        this.finish(text);
        return;
      }
      if (this.kind === "password") {
        this.finish(String(this.value || ""));
        return;
      }
      if (this.kind === "conflict") {
        this.finish({ action: "overwrite", apply_all: Boolean(this.applyAll) });
        return;
      }
      if (this.kind === "update") {
        this.finish("update");
        return;
      }
      this.finish(true);
    },
    /** 冲突框选择跳过；更新框选择跳过这个版本。 */
    skip() {
      if (this.kind === "update") {
        this.finish("skip");
        return;
      }
      this.finish({ action: "skip", apply_all: Boolean(this.applyAll) });
    },
    /** 取消当前弹窗。更新框关闭视为本次不处理。 */
    cancel() {
      if (this.kind === "prompt" || this.kind === "password") {
        this.finish(null);
        return;
      }
      if (this.kind === "conflict") {
        this.finish({ action: "cancel", apply_all: false });
        return;
      }
      if (this.kind === "update") {
        this.finish("later");
        return;
      }
      this.finish(false);
    },
    /** 结束等待并关闭弹窗。 */
    finish(result: any) {
      const resolve = this.resolve;
      this.open = false;
      this.value = "";
      this.validate = null;
      this.resolve = null;
      resolve?.(result);
    },
  },
});
