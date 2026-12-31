/** 产品官网交互：语言切换、移动导航、截图预览。 */
const RELEASES_URL = "https://github.com/jiangfolio/uterm/releases";
const LANGUAGE_STORAGE_KEY = "uterm-website-language";

const copy = {
  en: {
    title: "UTerm — Free Desktop SSH Workspace",
    description:
      "UTerm is a free, open-source cross-platform desktop SSH workspace for macOS, Windows, and Linux.",
    "nav.features": "Features",
    "nav.security": "Security",
    "nav.architecture": "Architecture",
    "nav.download": "Download",
    "nav.faq": "FAQ",
    "nav.cta": "Download",
    langSwitch: "Change language",
    menuOpen: "Open menu",
    menuClose: "Close menu",
    "hero.title1": "Free Refined Agent",
    "hero.title2": "Cross-Platform SSH Workspace",
    "hero.lead":
      "UTerm is a free open-source desktop SSH workspace for macOS, Windows, and Linux, with a refined interface and Agent support.",
    "hero.cta": "Download free",
    "hero.secondary": "See features",
    "features.title": "Core features",
    "features.lead":
      "No subscription, no account. The same clear cross-platform workflow and Agent experience on macOS, Windows, and Linux.",
    "features.hosts.title": "Host management",
    "features.hosts.body":
      "Search saved hosts and import SSH config\nwith key, password, or SSH Agent auth.",
    "features.terminal.title": "Tabbed terminal",
    "features.terminal.body":
      "Tabbed SSH and local shells\nwith detachable windows and font controls.",
    "features.sftp.title": "SFTP file manager",
    "features.sftp.body":
      "Dual-pane transfers with text editing\nand hash checks before and after copy.",
    "features.snippets.title": "Command snippets",
    "features.snippets.body":
      "Save trusted commands and run them now\nor insert them into the terminal.",
    "features.agent.title": "Agent",
    "features.agent.body":
      "Powered by a large language model\nwith confirmation before each command.",
    "features.local.title": "Free cross-platform edition",
    "features.local.body":
      "Free with every feature and no account\non macOS Windows and Linux.",
    "preview.title": "Workspace preview",
    "preview.lead": "Hosts, files, snippets, terminal, and an Agent share the same window.",
    "preview.hosts": "Hosts",
    "preview.sftp": "Files",
    "preview.snippets": "Snippets",
    "preview.terminal": "Terminal",
    "preview.split": "Terminal + SFTP",
    "preview.side": "Terminal snippets",
    "preview.agent": "Agent",
    "preview.appearance": "Appearance",
    "preview.agentSettings": "Agent settings",
    "split.title": "Integrated file management",
    "split.body":
      "Open SFTP under the session, browse local and remote panes, and keep hidden files independently visible. Snippets can stay in the sidebar while you type.",
    "split.cta": "Get the installer",
    "security.title": "Local security and direct SSH",
    "security.lead": "UTerm keeps connection data on your machine and asks before Agent commands run.",
    "security.vault.title": "Encrypted local vault",
    "security.vault.body":
      "Passwords and private keys are stored in a local AES-GCM vault, not in a cloud account.",
    "security.fingerprint.title": "Host fingerprint check",
    "security.fingerprint.body":
      "The first connection verifies the host fingerprint. A later mismatch is treated as a risk and rejected.",
    "security.direct.title": "Direct SSH",
    "security.direct.body":
      "Sessions connect to your servers directly. There is no required proxy, sync service, or sign-in.",
    "architecture.title": "Technology architecture",
    "architecture.lead":
      "Wails 3 bridges desktop and Go, Eino powers Agent, and Vue 3 renders the interface.",
    "architecture.vue.layer": "Vue 3 interface layer",
    "architecture.vue.body":
      "Terminal, SFTP, and Agent panel rendering\nwith one polished visual system.",
    "architecture.wails.layer": "Wails 3 desktop bridge",
    "architecture.wails.body":
      "Native windows, events, and Go bindings\nwith one shared codebase across platforms.",
    "architecture.eino.layer": "Eino Agent runtime",
    "architecture.eino.body":
      "Agent orchestration and model access,\nwith confirmation before commands run.",
    "download.title": "UTerm installers",
    "download.lead":
      "Full features, no trial, no paywall. Installers for Linux, Windows, and macOS are published on GitHub Releases.",
    "download.linux": ".deb and .rpm for amd64 and arm64",
    "download.windows": "Installer for amd64 and arm64",
    "download.macos": "Universal disk image",
    "download.cta": "Open Releases",
    "faq.title": "Frequently asked questions",
    "faq.q1": "Is UTerm free?",
    "faq.a1":
      "Yes. UTerm is open source under the Apache License 2.0. All features are available without a trial, subscription, or paid tier.",
    "faq.q2": "Do I need an account?",
    "faq.a2": "No. Hosts, snippets, and credentials stay on the local machine.",
    "faq.q3": "Is UTerm cross-platform?",
    "faq.a3":
      "Yes. UTerm runs on macOS, Windows, and Linux with the same layout and core workflows; shortcuts follow each system's conventions.",
    "faq.q4": "Does the Agent run commands automatically?",
    "faq.a4":
      "No. The Agent is powered by a large language model, and every command waits for your confirmation before it runs.",
    "faq.q5": "Which systems are supported?",
    "faq.a5":
      "Linux amd64 and arm64, Windows amd64 and arm64, and macOS as a universal disk image.",
    "footer.copy": "A free, open-source desktop SSH workspace for macOS, Windows, and Linux.",
    "footer.product": "Product",
    "footer.links.features": "Core features",
    "footer.links.preview": "Workspace preview",
    "footer.links.architecture": "Technology architecture",
    "footer.links.download": "UTerm installers",
    "footer.resources": "Resources",
    "footer.links.source": "Source code",
    "footer.links.releases": "GitHub Releases",
    "footer.links.license": "Apache-2.0 license",
    "footer.links.faq": "FAQ",
    "footer.platforms": "Platforms",
    "footer.note": "Free and open source · Apache-2.0",
  },
  zh: {
    title: "UTerm — 免费桌面 SSH 工作台",
    description:
      "UTerm 是一款完全免费的跨平台桌面 SSH 工作台，支持 macOS、Windows 与 Linux。",
    "nav.features": "功能",
    "nav.security": "安全",
    "nav.architecture": "技术架构",
    "nav.download": "下载",
    "nav.faq": "常见问题",
    "nav.cta": "下载",
    langSwitch: "切换语言",
    menuOpen: "打开菜单",
    menuClose: "关闭菜单",
    "hero.title1": "免费 好看 Agent",
    "hero.title2": "跨平台 SSH 工作台",
    "hero.lead":
      "UTerm 是一款免费开源的桌面 SSH 工作台，支持 macOS、Windows 与 Linux，界面耐看，Agent 大模型支持。",
    "hero.cta": "免费下载",
    "hero.secondary": "查看功能",
    "features.title": "核心功能",
    "features.lead": "没有订阅、不用账号；macOS、Windows、Linux 共享同一套工作区、操作流程与 Agent 体验。",
    "features.hosts.title": "主机管理",
    "features.hosts.body": "分组搜索已保存主机，\n支持 SSH 配置导入与常用认证方式。",
    "features.terminal.title": "多标签终端",
    "features.terminal.body": "SSH 与本地终端支持多标签，\n也支持独立窗口与字体字号调整。",
    "features.sftp.title": "终端旁的 SFTP",
    "features.sftp.body": "左右分栏传输与文本编辑，\n传输前后均进行哈希校验。",
    "features.snippets.title": "脚本片段",
    "features.snippets.body": "常用命令保存后即可调用，\n支持立即执行或仅填入终端。",
    "features.agent.title": "Agent",
    "features.agent.body": "右侧 Agent 由大模型提供支持，\n每条命令执行前都会等你确认。",
    "features.local.title": "免费跨平台版本",
    "features.local.body": "完整功能永久免费，无需账号；\nmacOS、Windows、Linux 均可使用。",
    "preview.title": "工作界面预览",
    "preview.lead": "主机、文件、脚本片段、终端与 Agent 共用同一个窗口。",
    "preview.hosts": "主机",
    "preview.sftp": "文件",
    "preview.snippets": "脚本片段",
    "preview.terminal": "终端",
    "preview.split": "终端 + SFTP",
    "preview.side": "终端脚本",
    "preview.agent": "Agent",
    "preview.appearance": "外观",
    "preview.agentSettings": "Agent 设置",
    "split.title": "一体化文件管理",
    "split.body": "在会话下方打开 SFTP，浏览本地和远程目录，隐藏文件可单独开关。输入时也可把脚本片段留在侧栏。",
    "split.cta": "获取安装包",
    "security.title": "本地安全与直连",
    "security.lead": "连接数据留在本机，Agent 命令执行前会先询问。",
    "security.vault.title": "本地加密保险库",
    "security.vault.body": "密码和私钥保存在本机 AES-GCM 保险库中，不依赖云端账号。",
    "security.fingerprint.title": "主机指纹核对",
    "security.fingerprint.body": "首次连接会核对主机指纹。之后若指纹不一致，会按风险拒绝。",
    "security.direct.title": "直接 SSH 连接",
    "security.direct.body": "会话直接连到你的服务器，不需要代理、同步服务或登录。",
    "architecture.title": "技术架构",
    "architecture.lead": "Wails 3 负责桌面与 Go 桥接，Eino 负责 Agent，Vue 3 负责界面渲染。",
    "architecture.vue.layer": "Vue 3 界面层",
    "architecture.vue.body": "组件化渲染终端、SFTP 与 Agent 面板，\n统一交互细节与界面质感。",
    "architecture.wails.layer": "Wails 3 桌面桥接",
    "architecture.wails.body": "原生窗口、事件通信与 Go 后端调用，\n三平台共用一套桌面代码。",
    "architecture.eino.layer": "Eino Agent 引擎",
    "architecture.eino.body": "Eino 负责 Agent 编排、工具调用\n与模型接入，命令执行前等待确认。",
    "download.title": "UTerm 安装包",
    "download.lead": "完整功能、没有试用期、没有付费墙。Linux、Windows 和 macOS 安装包发布在 GitHub Releases。",
    "download.linux": "amd64 与 arm64 的 .deb、.rpm",
    "download.windows": "amd64 与 arm64 安装包",
    "download.macos": "universal 磁盘镜像",
    "download.cta": "打开 Releases",
    "faq.title": "常见问题",
    "faq.q1": "UTerm 免费吗？",
    "faq.a1": "免费。UTerm 以 Apache License 2.0 开源，所有功能直接可用，没有试用期、订阅或付费版本。",
    "faq.q2": "需要注册账号吗？",
    "faq.a2": "不需要。主机、脚本片段和凭据都保存在本机。",
    "faq.q3": "UTerm 支持跨平台吗？",
    "faq.a3": "支持。UTerm 可在 macOS、Windows 与 Linux 上运行，界面布局和核心操作流程相同；各平台快捷键遵循对应系统的习惯。",
    "faq.q4": "Agent 会直接执行命令吗？",
    "faq.a4": "不会。Agent 由大模型提供支持，但每条命令执行前都会等你确认。",
    "faq.q5": "支持哪些系统？",
    "faq.a5": "Linux amd64 与 arm64、Windows amd64 与 arm64，以及 macOS universal 磁盘镜像。",
    "footer.copy": "面向 macOS、Windows 与 Linux 的免费开源桌面 SSH 工作台。",
    "footer.product": "产品",
    "footer.links.features": "核心功能",
    "footer.links.preview": "工作界面预览",
    "footer.links.architecture": "技术架构",
    "footer.links.download": "UTerm 安装包",
    "footer.resources": "资源",
    "footer.links.source": "源代码",
    "footer.links.releases": "GitHub Releases",
    "footer.links.license": "Apache-2.0 许可证",
    "footer.links.faq": "常见问题",
    "footer.platforms": "平台",
    "footer.note": "免费开源 · Apache-2.0",
  },
};

const previewAlts = {
  en: {
    hosts: "UTerm hosts",
    sftp: "UTerm file transfer",
    snippets: "UTerm snippets",
    terminal: "UTerm local terminal",
    "terminal-sftp": "UTerm terminal with SFTP split",
    "terminal-snippets": "UTerm terminal with snippets sidebar",
    "terminal-agent": "UTerm terminal with Agent panel",
    "settings-appearance": "UTerm appearance settings",
    "settings-agent": "UTerm Agent settings",
  },
  zh: {
    hosts: "UTerm 主机一览",
    sftp: "UTerm 文件传输",
    snippets: "UTerm 脚本片段",
    terminal: "UTerm 本地终端",
    "terminal-sftp": "UTerm 终端与 SFTP 分栏",
    "terminal-snippets": "UTerm 终端右侧脚本片段",
    "terminal-agent": "UTerm 终端与 Agent 面板",
    "settings-appearance": "UTerm 外观设置",
    "settings-agent": "UTerm Agent 设置",
  },
};

let currentLang = "en";

function normalizeLanguage(language) {
  if (typeof language !== "string") {
    return null;
  }
  const tag = language.trim().toLowerCase().replaceAll("_", "-");
  if (tag === "zh" || tag.startsWith("zh-")) {
    return "zh";
  }
  if (tag === "en" || tag.startsWith("en-")) {
    return "en";
  }
  return null;
}

function detectBrowserLanguage() {
  const languages = Array.from(navigator.languages || []);
  if (navigator.language) {
    languages.push(navigator.language);
  }
  for (const language of languages) {
    const supported = normalizeLanguage(language);
    if (supported) {
      return supported;
    }
  }
  return "en";
}

function readLanguageFromUrl() {
  return normalizeLanguage(new URLSearchParams(window.location.search).get("lang"));
}

function readStoredLanguage() {
  try {
    return normalizeLanguage(window.localStorage.getItem(LANGUAGE_STORAGE_KEY));
  } catch {
    return null;
  }
}

function storeLanguage(language) {
  try {
    window.localStorage.setItem(LANGUAGE_STORAGE_KEY, language);
  } catch {
    // Storage may be unavailable in privacy mode; switching still works for this page.
  }
}

function syncLanguageInUrl(language) {
  const url = new URL(window.location.href);
  if (!url.searchParams.has("lang")) {
    return;
  }
  url.searchParams.set("lang", language);
  window.history.replaceState(window.history.state, "", url);
}

function applyLanguage(lang) {
  const pack = copy[lang] || copy.en;
  currentLang = copy[lang] ? lang : "en";
  document.documentElement.lang = currentLang === "zh" ? "zh-CN" : "en";
  document.title = pack.title;

  const description = document.querySelector('meta[name="description"]');
  if (description) {
    description.setAttribute("content", pack.description);
  }

  document.querySelectorAll("[data-i18n]").forEach((node) => {
    const key = node.getAttribute("data-i18n");
    if (key && pack[key]) {
      node.textContent = pack[key];
    }
  });

  const langToggle = document.getElementById("lang-toggle");
  if (langToggle) {
    langToggle.setAttribute("aria-label", pack.langSwitch);
    langToggle.setAttribute("title", pack.langSwitch);
  }
  document.querySelectorAll(".lang-option").forEach((option) => {
    const selected = option.getAttribute("data-lang") === currentLang;
    option.setAttribute("aria-checked", selected ? "true" : "false");
  });

  const menuToggle = document.getElementById("menu-toggle");
  if (menuToggle) {
    const opened = menuToggle.getAttribute("aria-expanded") === "true";
    menuToggle.setAttribute("aria-label", opened ? pack.menuClose : pack.menuOpen);
  }

  const activeTab = document.querySelector(".preview-tab.is-active");
  const previewImage = document.getElementById("preview-image");
  if (activeTab && previewImage) {
    const shot = activeTab.getAttribute("data-shot");
    previewImage.alt = previewAlts[currentLang][shot] || previewImage.alt;
  }
}

function showPreview(shot) {
  if (!shot || !previewAlts.en[shot]) {
    return;
  }

  const previewImage = document.getElementById("preview-image");
  const previewFrame = previewImage && previewImage.closest(".preview-frame");
  if (!previewImage || !previewFrame) {
    return;
  }

  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const applyShot = () => {
    previewImage.src = "./assets/screenshots/" + shot + ".png";
    previewImage.alt = previewAlts[currentLang][shot] || previewImage.alt;
    previewFrame.classList.remove("is-switching");
  };

  if (reduceMotion) {
    applyShot();
  } else {
    previewFrame.classList.add("is-switching");
    window.setTimeout(applyShot, 160);
  }

  document.querySelectorAll(".preview-tab").forEach((tab) => {
    const selected = tab.getAttribute("data-shot") === shot;
    tab.classList.toggle("is-active", selected);
    tab.setAttribute("aria-selected", selected ? "true" : "false");
  });

  const previewTabs = document.querySelector(".preview-tabs");
  const selectedTab = document.querySelector(".preview-tab.is-active");
  if (previewTabs && selectedTab && previewTabs.scrollWidth > previewTabs.clientWidth) {
    const tabsRect = previewTabs.getBoundingClientRect();
    const tabRect = selectedTab.getBoundingClientRect();
    const targetLeft =
      previewTabs.scrollLeft + (tabRect.left - tabsRect.left) - (previewTabs.clientWidth - tabRect.width) / 2;
    previewTabs.scrollTo({
      left: Math.max(0, targetLeft),
      behavior: reduceMotion ? "auto" : "smooth",
    });
  }
}

function bindReveal() {
  const nodes = document.querySelectorAll(".reveal");
  if (!nodes.length) {
    return;
  }

  const belowFoldNodes = [];
  nodes.forEach((node) => {
    if (node.closest(".hero")) {
      node.classList.add("is-visible");
    } else {
      belowFoldNodes.push(node);
    }
  });

  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
    belowFoldNodes.forEach((node) => node.classList.add("is-visible"));
    return;
  }

  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) {
          return;
        }
        entry.target.classList.add("is-visible");
        observer.unobserve(entry.target);
      });
    },
    { threshold: 0.14, rootMargin: "0px 0px -7% 0px" }
  );

  belowFoldNodes.forEach((node) => observer.observe(node));
}

function bindScrollEffects() {
  const header = document.querySelector(".site-header");
  let scheduled = false;

  const update = () => {
    const scrollable = document.documentElement.scrollHeight - window.innerHeight;
    const progress = scrollable > 0 ? Math.min(1, Math.max(0, window.scrollY / scrollable)) : 0;
    document.documentElement.style.setProperty("--scroll-progress", progress.toFixed(4));
    if (header) {
      header.classList.toggle("is-scrolled", window.scrollY > 12);
    }
    scheduled = false;
  };

  const scheduleUpdate = () => {
    if (!scheduled) {
      scheduled = true;
      window.requestAnimationFrame(update);
    }
  };

  window.addEventListener("scroll", scheduleUpdate, { passive: true });
  window.addEventListener("resize", scheduleUpdate, { passive: true });
  update();
}

function bindLanguageMenu() {
  const switcher = document.getElementById("lang-switcher");
  const toggle = document.getElementById("lang-toggle");
  const options = document.getElementById("lang-options");
  if (!switcher || !toggle || !options) {
    return;
  }

  const optionButtons = Array.from(options.querySelectorAll(".lang-option"));
  const closeMenu = (restoreFocus = false) => {
    options.hidden = true;
    toggle.setAttribute("aria-expanded", "false");
    if (restoreFocus) {
      toggle.focus();
    }
  };
  const openMenu = () => {
    options.hidden = false;
    toggle.setAttribute("aria-expanded", "true");
    const selected = optionButtons.find((option) => option.getAttribute("aria-checked") === "true");
    (selected || optionButtons[0])?.focus();
  };

  toggle.addEventListener("click", (event) => {
    event.stopPropagation();
    if (options.hidden) {
      openMenu();
    } else {
      closeMenu();
    }
  });

  toggle.addEventListener("keydown", (event) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      openMenu();
    }
  });

  optionButtons.forEach((option) => {
    option.addEventListener("click", () => {
      const language = option.getAttribute("data-lang");
      if (!language) {
        return;
      }
      storeLanguage(language);
      syncLanguageInUrl(language);
      applyLanguage(language);
      closeMenu(true);
    });
  });

  options.addEventListener("keydown", (event) => {
    const currentIndex = optionButtons.indexOf(document.activeElement);
    let nextIndex = null;
    if (event.key === "Escape") {
      event.preventDefault();
      closeMenu(true);
      return;
    }
    if (event.key === "ArrowDown") {
      nextIndex = (currentIndex + 1) % optionButtons.length;
    } else if (event.key === "ArrowUp") {
      nextIndex = (currentIndex - 1 + optionButtons.length) % optionButtons.length;
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = optionButtons.length - 1;
    }
    if (nextIndex !== null) {
      event.preventDefault();
      optionButtons[nextIndex].focus();
    }
  });

  document.addEventListener("click", (event) => {
    if (!options.hidden && !switcher.contains(event.target)) {
      closeMenu();
    }
  });
}

function bindMenu() {
  const menuToggle = document.getElementById("menu-toggle");
  const nav = document.getElementById("site-nav");
  if (!menuToggle || !nav) {
    return;
  }

  menuToggle.addEventListener("click", () => {
    const opened = nav.classList.toggle("is-open");
    menuToggle.setAttribute("aria-expanded", opened ? "true" : "false");
    applyLanguage(currentLang);
  });

  nav.querySelectorAll("a").forEach((link) => {
    link.addEventListener("click", () => {
      nav.classList.remove("is-open");
      menuToggle.setAttribute("aria-expanded", "false");
      applyLanguage(currentLang);
    });
  });
}

function bindPreview() {
  const tabs = Array.from(document.querySelectorAll(".preview-tab"));
  tabs.forEach((tab, index) => {
    tab.addEventListener("click", () => {
      showPreview(tab.getAttribute("data-shot"));
    });

    tab.addEventListener("keydown", (event) => {
      let nextIndex = null;
      if (event.key === "ArrowRight" || event.key === "ArrowDown") {
        nextIndex = (index + 1) % tabs.length;
      } else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
        nextIndex = (index - 1 + tabs.length) % tabs.length;
      } else if (event.key === "Home") {
        nextIndex = 0;
      } else if (event.key === "End") {
        nextIndex = tabs.length - 1;
      }
      if (nextIndex === null) {
        return;
      }
      event.preventDefault();
      const nextTab = tabs[nextIndex];
      nextTab.focus();
      showPreview(nextTab.getAttribute("data-shot"));
    });
  });
}

function bindPage() {
  document.querySelectorAll('a[href*="github.com/jiangfolio/uterm/releases"]').forEach((link) => {
    link.setAttribute("href", RELEASES_URL);
  });

  window.addEventListener("languagechange", () => {
    if (!readStoredLanguage() && !readLanguageFromUrl()) {
      applyLanguage(detectBrowserLanguage());
    }
  });

  bindLanguageMenu();
  bindMenu();
  bindPreview();
  bindReveal();
  bindScrollEffects();
}

applyLanguage(readLanguageFromUrl() || readStoredLanguage() || detectBrowserLanguage());
bindPage();
