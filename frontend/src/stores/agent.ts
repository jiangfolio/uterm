import { defineStore } from "pinia";
import { getPref, setPref } from "@/services/prefs";

const storageKey = "uterm.agent.chats";
const maxChats = 40;
const maxMessages = 200;
let persistTimer = 0;

function newId() {
  return crypto.randomUUID().replace(/-/g, "");
}

function welcomeMessage(text: string) {
  return { id: "welcome", role: "assistant", text };
}

function emptyChat(welcome: string, modelId = "") {
  return {
    id: newId(),
    title: "",
    model_id: modelId,
    updated_at: Date.now(),
    messages: [welcomeMessage(welcome)],
  };
}

function readStored() {
  try {
    const raw = JSON.parse(getPref(storageKey) || "[]");
    return Array.isArray(raw) ? raw : [];
  } catch {
    return [];
  }
}

/** Agent 对话历史，关闭面板后仍保留。 */
export const useAgentStore = defineStore("agent", {
  state: () => ({
    chats: [] as any[],
    activeId: "",
    ready: false,
  }),
  getters: {
    active(state) {
      return state.chats.find((item) => item.id === state.activeId) || null;
    },
    messages(): any[] {
      return this.active?.messages || [];
    },
    historyList(state) {
      return [...state.chats]
        .filter((item) => item.messages?.some((msg: any) => msg.role === "user" && msg.text))
        .sort((a, b) => Number(b.updated_at || 0) - Number(a.updated_at || 0));
    },
  },
  actions: {
    persist() {
      window.clearTimeout(persistTimer);
      persistTimer = 0;
      if (!this.ready) {
        return;
      }
      const payload = this.chats.slice(0, maxChats).map((chat) => ({
        id: chat.id,
        title: chat.title,
        model_id: chat.model_id || "",
        updated_at: chat.updated_at,
        messages: (chat.messages || [])
          .filter((item: any) => item.id !== "welcome" && (item.role === "user" || item.role === "assistant" || item.role === "command" || item.role === "plan"))
          .slice(-maxMessages),
      }));
      void setPref(storageKey, JSON.stringify(payload));
    },
    /** 首次进入时恢复本地历史，没有记录则开一个空对话。 */
    ensure(welcome: string) {
      // 1. 已初始化则只补欢迎语
      // 2. 读取本地历史
      // 3. 没有可用对话时新建
      if (this.ready) {
        if (this.active && !this.active.messages?.length) {
          this.active.messages = [welcomeMessage(welcome)];
        }
        return;
      }
      const stored = readStored()
        .filter((item: any) => item?.id)
        .map((item: any) => ({
          id: String(item.id),
          title: String(item.title || ""),
          model_id: String(item.model_id || ""),
          updated_at: Number(item.updated_at || Date.now()),
          messages: [welcomeMessage(welcome), ...((item.messages || []) as any[])],
        }))
        .sort((a: any, b: any) => Number(b.updated_at || 0) - Number(a.updated_at || 0));
      this.chats = stored;
      this.activeId = stored[0]?.id || "";
      if (!this.activeId) {
        const chat = emptyChat(welcome);
        this.chats = [chat];
        this.activeId = chat.id;
      }
      this.ready = true;
    },
    touch() {
      if (!this.active) {
        return;
      }
      this.active.updated_at = Date.now();
      const firstUser = this.active.messages.find((item: any) => item.role === "user" && item.text);
      if (firstUser) {
        this.active.title = String(firstUser.text).replace(/\s+/g, " ").slice(0, 40);
      }
      this.chats = [this.active, ...this.chats.filter((item) => item.id !== this.activeId)].slice(0, maxChats);
      window.clearTimeout(persistTimer);
      persistTimer = window.setTimeout(() => this.persist(), 240);
    },
    setModel(modelId: string) {
      if (!this.active) {
        return;
      }
      this.active.model_id = String(modelId || "");
      this.touch();
    },
    newChat(welcome: string, modelId = "") {
      const chat = emptyChat(welcome, modelId);
      this.chats = [chat, ...this.chats.filter((item) => item.messages?.some((msg: any) => msg.role === "user"))].slice(
        0,
        maxChats,
      );
      this.activeId = chat.id;
      this.persist();
    },
    openChat(id: string, welcome: string) {
      const chat = this.chats.find((item) => item.id === id);
      if (!chat) {
        return;
      }
      if (!chat.messages?.length || chat.messages[0]?.id !== "welcome") {
        chat.messages = [welcomeMessage(welcome), ...(chat.messages || [])];
      }
      this.activeId = id;
    },
    removeChat(id: string, welcome: string) {
      this.chats = this.chats.filter((item) => item.id !== id);
      if (this.activeId === id) {
        if (!this.chats.length) {
          const chat = emptyChat(welcome);
          this.chats = [chat];
          this.activeId = chat.id;
        } else {
          this.activeId = this.chats[0].id;
          this.openChat(this.activeId, welcome);
        }
      }
      this.persist();
    },
  },
});
