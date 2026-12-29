import { defineStore } from "pinia";
import { hostsApi } from "@/services/api";
import { i18n } from "@/i18n";
import type { Host, HostGroup } from "@/types/models";

/** 主机与分组数据。 */
export const useHostsStore = defineStore("hosts", {
  state: () => ({
    hosts: [] as Host[],
    groups: [] as HostGroup[],
    keyword: "",
    loading: false,
    error: "",
  }),
  getters: {
    recent(state) {
      return [...state.hosts]
        .filter((item) => item.last_connected_at)
        .sort((a, b) => b.last_connected_at.localeCompare(a.last_connected_at))
        .slice(0, 8);
    },
  },
  actions: {
    /** 加载分组和主机列表。 */
    async load(keyword?: string) {
      this.loading = true;
      this.error = "";
      this.keyword = keyword ?? this.keyword;
      try {
        const [groups, hosts] = await Promise.all([
          hostsApi.ListGroups(),
          hostsApi.ListHosts(this.keyword),
        ]);
        this.groups = (groups || []) as HostGroup[];
        this.hosts = (hosts || []) as Host[];
      } catch (err: any) {
        this.error = err?.message || i18n.global.t("hosts.loadFailed");
      } finally {
        this.loading = false;
      }
    },
  },
});
