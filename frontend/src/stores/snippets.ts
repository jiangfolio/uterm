import { defineStore } from "pinia";
import { snippetApi } from "@/services/api";
import { i18n } from "@/i18n";
import type { Snippet } from "@/types/models";

/** 脚本片段列表。 */
export const useSnippetsStore = defineStore("snippets", {
  state: () => ({
    items: [] as Snippet[],
    keyword: "",
    loading: false,
    error: "",
  }),
  getters: {
    visible(state) {
      const q = state.keyword.trim().toLowerCase();
      if (!q) {
        return state.items;
      }
      return state.items.filter((item) => `${item.name} ${item.command} ${item.remark}`.toLowerCase().includes(q));
    },
  },
  actions: {
    /** 拉取全部脚本片段。 */
    async load() {
      this.loading = true;
      this.error = "";
      try {
        this.items = ((await snippetApi.ListSnippets()) || []) as Snippet[];
      } catch (err: any) {
        this.error = err?.message || i18n.global.t("snippet.loadFailed");
      } finally {
        this.loading = false;
      }
    },
  },
});
