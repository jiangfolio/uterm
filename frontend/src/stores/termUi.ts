import { defineStore } from "pinia";
import { getPref, setPref } from "@/services/prefs";

/** 终端命令输入栏开关。 */
export const useTermUiStore = defineStore("termUi", {
  state: () => ({
    cmdBarOpen: getPref("uterm.term.cmdbar") === "1",
  }),
  actions: {
    /** 从本地偏好恢复命令栏显示状态。 */
    hydrate() {
      this.cmdBarOpen = getPref("uterm.term.cmdbar") === "1";
    },
    /** 切换命令输入栏，并记住选择。 */
    toggleCmdBar() {
      this.cmdBarOpen = !this.cmdBarOpen;
      void setPref("uterm.term.cmdbar", this.cmdBarOpen ? "1" : "0");
    },
  },
});
