/** 产品官网交互：语言切换、移动导航、截图预览。 */
const RELEASES_URL = "https://github.com/jiangbyte/uterm/releases";
const LANGUAGE_STORAGE_KEY = "uterm-website-language";

const copy = {
  en: {
    title: "UTerm — Desktop SSH Client",
    description: "UTerm is a desktop SSH terminal and file manager for Linux, macOS, and Windows.",
    "nav.features": "Features",
    "nav.security": "Security",
    "nav.download": "Download",
    "nav.faq": "FAQ",
    "nav.cta": "Download",
    langToggle: "中文",
    langSwitch: "Switch language to Chinese",
    menuOpen: "Open menu",
    menuClose: "Close menu",
    "hero.title": "Desktop SSH Client",
    "hero.lead": "Hosts, terminal, SFTP, snippets, and an Agent panel in one window.",
    "hero.cta": "Download UTerm",
    "hero.secondary": "See features",
    "features.title": "Built to keep you in the session",
    "features.lead": "Save a host once, then connect, move files, and run the commands you already trust.",
    "features.hosts.title": "Connect with one click",
    "features.hosts.body":
      "Group and search saved hosts, or import them from the local SSH config. Passwords, private keys, and SSH Agent are supported.",
    "features.terminal.title": "Tabbed terminal",
    "features.terminal.body":
      "SSH and local shells open in tabs, and a session can be detached into its own window. Font family and size stay adjustable.",
    "features.sftp.title": "SFTP beside the shell",
    "features.sftp.body":
      "Dual-pane file transfer with upload, download, and text editing. Transfers are hashed before and after copy.",
    "features.snippets.title": "Snippets on hand",
    "features.snippets.body":
      "Save frequently used commands, then run them immediately or insert them into the current terminal.",
    "features.agent.title": "Agent with confirmation",
    "features.agent.body":
      "The right-side panel continues troubleshooting from the current terminal. Commands wait for confirmation before they run.",
    "features.local.title": "Works without an account",
    "features.local.body":
      "Hosts and credentials stay on this machine. Install from GitHub Releases and connect directly over SSH.",
    "preview.title": "A workspace that stays out of the way",
    "preview.lead": "Hosts, files, snippets, and the terminal share the same window.",
    "preview.hosts": "Hosts",
    "preview.sftp": "Files",
    "preview.snippets": "Snippets",
    "preview.terminal": "Terminal",
    "preview.split": "Terminal + SFTP",
    "preview.side": "Terminal snippets",
    "preview.agent": "Agent",
    "preview.appearance": "Appearance",
    "preview.agentSettings": "Agent settings",
    "split.title": "Manage files without leaving the terminal",
    "split.body":
      "Open SFTP under the session, browse local and remote panes, and keep hidden files independently visible. Snippets can stay in the sidebar while you type.",
    "split.cta": "Get the installer",
    "security.title": "Local, direct, and confirmable",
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
    "download.title": "Download UTerm",
    "download.lead": "Installers for Linux, Windows, and macOS are published on GitHub Releases.",
    "download.linux": ".deb and .rpm for amd64 and arm64",
    "download.windows": "Installer for amd64 and arm64",
    "download.macos": "Universal disk image",
    "download.cta": "Open Releases",
    "faq.title": "Frequently asked questions",
    "faq.q1": "Is UTerm free?",
    "faq.a1": "Yes. UTerm is open source under the GNU GPL v3. Download the installer from GitHub Releases.",
    "faq.q2": "Do I need an account?",
    "faq.a2": "No. Hosts, snippets, and credentials stay on the local machine.",
    "faq.q3": "Which authentication methods are supported?",
    "faq.a3": "Password, private key, and SSH Agent. The first connection verifies the host fingerprint.",
    "faq.q4": "Does UTerm include file transfer?",
    "faq.a4":
      "Yes. Dual-pane SFTP supports upload, download, text editing, and hash verification around each transfer.",
    "faq.q5": "Which systems are supported?",
    "faq.a5": "Linux amd64 and arm64, Windows amd64 and arm64, and macOS as a universal disk image.",
    "footer.copy": "Desktop SSH terminal and file manager. GPL-3.0.",
    "footer.releases": "GitHub Releases",
  },
  zh: {
    title: "UTerm — 桌面 SSH 客户端",
    description: "UTerm 是面向 Linux、macOS 和 Windows 的桌面 SSH 终端与文件管理器。",
    "nav.features": "功能",
    "nav.security": "安全",
    "nav.download": "下载",
    "nav.faq": "常见问题",
    "nav.cta": "下载",
    langToggle: "EN",
    langSwitch: "切换为英文",
    menuOpen: "打开菜单",
    menuClose: "关闭菜单",
    "hero.title": "桌面 SSH 客户端",
    "hero.lead": "主机、终端、SFTP、脚本片段和 Agent 面板，都在同一个窗口里。",
    "hero.cta": "下载 UTerm",
    "hero.secondary": "查看功能",
    "features.title": "让你一直留在当前会话里",
    "features.lead": "主机保存一次，之后即可连接、传文件，并运行你已经信任的命令。",
    "features.hosts.title": "一键连接",
    "features.hosts.body": "分组、搜索已保存主机，也可从本机 SSH 配置导入。支持密码、私钥和 SSH Agent。",
    "features.terminal.title": "多标签终端",
    "features.terminal.body": "SSH 与本地终端以标签打开，会话也可拆到独立窗口。字号和字体可调整。",
    "features.sftp.title": "终端旁的 SFTP",
    "features.sftp.body": "左右分栏传输，支持上传、下载和文本编辑。拷贝前后都会做哈希校验。",
    "features.snippets.title": "随时调用脚本片段",
    "features.snippets.body": "常用命令可保存后立即执行，或仅填入当前终端。",
    "features.agent.title": "需确认的 Agent",
    "features.agent.body": "右侧栏可结合当前终端继续排查。命令执行前需要确认。",
    "features.local.title": "无需账号",
    "features.local.body": "主机和凭据留在本机。从 GitHub Releases 安装后即可直接通过 SSH 连接。",
    "preview.title": "不抢戏的工作区",
    "preview.lead": "主机、文件、脚本片段和终端共用同一个窗口。",
    "preview.hosts": "主机",
    "preview.sftp": "文件",
    "preview.snippets": "脚本片段",
    "preview.terminal": "终端",
    "preview.split": "终端 + SFTP",
    "preview.side": "终端脚本",
    "preview.agent": "Agent",
    "preview.appearance": "外观",
    "preview.agentSettings": "Agent 设置",
    "split.title": "不用离开终端就能管文件",
    "split.body": "在会话下方打开 SFTP，浏览本地和远程目录，隐藏文件可单独开关。输入时也可把脚本片段留在侧栏。",
    "split.cta": "获取安装包",
    "security.title": "本地、直连、可确认",
    "security.lead": "连接数据留在本机，Agent 命令执行前会先询问。",
    "security.vault.title": "本地加密保险库",
    "security.vault.body": "密码和私钥保存在本机 AES-GCM 保险库中，不依赖云端账号。",
    "security.fingerprint.title": "主机指纹核对",
    "security.fingerprint.body": "首次连接会核对主机指纹。之后若指纹不一致，会按风险拒绝。",
    "security.direct.title": "直接 SSH 连接",
    "security.direct.body": "会话直接连到你的服务器，不需要代理、同步服务或登录。",
    "download.title": "下载 UTerm",
    "download.lead": "Linux、Windows 和 macOS 安装包发布在 GitHub Releases。",
    "download.linux": "amd64 与 arm64 的 .deb、.rpm",
    "download.windows": "amd64 与 arm64 安装包",
    "download.macos": "universal 磁盘镜像",
    "download.cta": "打开 Releases",
    "faq.title": "常见问题",
    "faq.q1": "UTerm 免费吗？",
    "faq.a1": "免费。UTerm 以 GNU GPL v3 开源，安装包从 GitHub Releases 下载。",
    "faq.q2": "需要注册账号吗？",
    "faq.a2": "不需要。主机、脚本片段和凭据都保存在本机。",
    "faq.q3": "支持哪些认证方式？",
    "faq.a3": "密码、私钥和 SSH Agent。首次连接会核对主机指纹。",
    "faq.q4": "支持文件传输吗？",
    "faq.a4": "支持。双栏 SFTP 可上传、下载、编辑文本，并在传输前后校验哈希。",
    "faq.q5": "支持哪些系统？",
    "faq.a5": "Linux amd64 与 arm64、Windows amd64 与 arm64，以及 macOS universal 磁盘镜像。",
    "footer.copy": "桌面 SSH 终端与文件管理。GPL-3.0。",
    "footer.releases": "GitHub Releases",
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

/** 把浏览器语言标签归一化为官网支持的语言。 */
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

/** 从浏览器按优先级排列的语言中选出首个受支持的选项。 */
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

/** 读取显式传入的语言参数，供分享链接或手动指定使用。 */
function readLanguageFromUrl() {
  const params = new URLSearchParams(window.location.search);
  return normalizeLanguage(params.get("lang"));
}

/** 读取用户手动切换后保存的语言偏好。 */
function readStoredLanguage() {
  try {
    return normalizeLanguage(window.localStorage.getItem(LANGUAGE_STORAGE_KEY));
  } catch {
    return null;
  }
}

/** 保存手动选择，存储不可用时仍允许当前页面切换。 */
function storeLanguage(language) {
  try {
    window.localStorage.setItem(LANGUAGE_STORAGE_KEY, language);
  } catch {
    // 隐私模式或禁用存储时忽略持久化，不影响本次手动切换。
  }
}

/** 若当前地址已显式指定语言，手动切换时一并更新，避免刷新后跳回旧值。 */
function syncLanguageInUrl(language) {
  const url = new URL(window.location.href);
  if (!url.searchParams.has("lang")) {
    return;
  }
  url.searchParams.set("lang", language);
  window.history.replaceState(window.history.state, "", url);
}

/** 按当前语言刷新页面文案。 */
function applyLanguage(lang) {
  // 1. 只接受已提供的语言包，缺省回落到英文
  const pack = copy[lang] || copy.en;
  currentLang = copy[lang] ? lang : "en";
  document.documentElement.lang = currentLang === "zh" ? "zh-CN" : "en";
  document.title = pack.title;
  const meta = document.querySelector('meta[name="description"]');
  if (meta) {
    meta.setAttribute("content", pack.description);
  }

  // 2. 把带 data-i18n 的节点替换成对应文案
  document.querySelectorAll("[data-i18n]").forEach((node) => {
    const key = node.getAttribute("data-i18n");
    if (key && pack[key]) {
      node.textContent = pack[key];
    }
  });

  // 3. 更新语言按钮和菜单按钮的可访问名称
  const langToggle = document.getElementById("lang-toggle");
  if (langToggle) {
    langToggle.textContent = pack.langToggle;
    langToggle.setAttribute("aria-label", pack.langSwitch);
    langToggle.setAttribute("title", pack.langSwitch);
  }
  const menuToggle = document.getElementById("menu-toggle");
  if (menuToggle) {
    const opened = menuToggle.getAttribute("aria-expanded") === "true";
    menuToggle.setAttribute("aria-label", opened ? pack.menuClose : pack.menuOpen);
  }

  // 4. 同步当前预览图的替代文本
  const activeTab = document.querySelector(".preview-tab.is-active");
  const previewImage = document.getElementById("preview-image");
  if (activeTab && previewImage) {
    const shot = activeTab.getAttribute("data-shot");
    previewImage.alt = previewAlts[currentLang][shot] || previewImage.alt;
  }
}

/** 切换截图预览。 */
function showPreview(shot) {
  // 1. 没有对应截图键时直接返回
  if (!shot) {
    return;
  }
  const previewImage = document.getElementById("preview-image");
  const previewFrame = previewImage && previewImage.closest(".preview-frame");
  if (!previewImage || !previewFrame) {
    return;
  }

  // 2. 先淡出当前图，再换成新截图并淡入
  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const applyShot = () => {
    previewImage.src = "./assets/screenshots/" + shot + ".png";
    previewImage.alt = (previewAlts[currentLang] && previewAlts[currentLang][shot]) || previewImage.alt;
    previewFrame.classList.remove("is-switching");
  };
  if (reduceMotion) {
    applyShot();
  } else {
    previewFrame.classList.add("is-switching");
    window.setTimeout(applyShot, 180);
  }

  // 3. 同步标签选中态
  document.querySelectorAll(".preview-tab").forEach((tab) => {
    const selected = tab.getAttribute("data-shot") === shot;
    tab.classList.toggle("is-active", selected);
    tab.setAttribute("aria-selected", selected ? "true" : "false");
  });

  // 4. 小屏横向标签栏较长时，把刚选中的标签滚动到中间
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

/** 滚动进入视口时按顺序显现区块。 */
function bindReveal() {
  // 1. 收集需要渐进显现的节点；没有节点时直接返回
  const nodes = document.querySelectorAll(".reveal");
  if (!nodes.length) {
    return;
  }

  // 2. 首屏内容加载后立即入场，不等待滚动观察，避免产品截图被藏在首屏下方
  const belowFoldNodes = [];
  nodes.forEach((node) => {
    if (node.closest(".hero")) {
      node.classList.add("is-visible");
    } else {
      belowFoldNodes.push(node);
    }
  });

  // 3. 用户要求减少动效时，其余区块也直接显示
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
    belowFoldNodes.forEach((node) => node.classList.add("is-visible"));
    return;
  }

  // 4. 下方区块进入视口后再依次显现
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
    { threshold: 0.16, rootMargin: "0px 0px -8% 0px" }
  );
  belowFoldNodes.forEach((node) => observer.observe(node));
}

/** 更新顶部阅读进度与导航栏滚动状态。 */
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

/** 在支持精细指针的设备上启用首屏光晕与卡片聚光效果。 */
function bindPointerEffects() {
  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const finePointer = window.matchMedia("(hover: hover) and (pointer: fine)").matches;
  if (reduceMotion || !finePointer) {
    return;
  }

  const hero = document.querySelector(".hero");
  if (hero) {
    hero.addEventListener("pointermove", (event) => {
      const rect = hero.getBoundingClientRect();
      const x = ((event.clientX - rect.left) / rect.width) * 100;
      const y = ((event.clientY - rect.top) / rect.height) * 100;
      hero.style.setProperty("--hero-pointer-x", x.toFixed(2) + "%");
      hero.style.setProperty("--hero-pointer-y", y.toFixed(2) + "%");
    });
    hero.addEventListener("pointerleave", () => {
      hero.style.removeProperty("--hero-pointer-x");
      hero.style.removeProperty("--hero-pointer-y");
    });
  }

  document.querySelectorAll(".feature-card, .security-grid article, .download-card").forEach((card) => {
    card.addEventListener("pointermove", (event) => {
      const rect = card.getBoundingClientRect();
      const x = ((event.clientX - rect.left) / rect.width) * 100;
      const y = ((event.clientY - rect.top) / rect.height) * 100;
      card.style.setProperty("--spot-x", x.toFixed(2) + "%");
      card.style.setProperty("--spot-y", y.toFixed(2) + "%");
    });
    card.addEventListener("pointerleave", () => {
      card.style.removeProperty("--spot-x");
      card.style.removeProperty("--spot-y");
    });
  });
}

/** 绑定官网交互。 */
function bindPage() {
  // 1. 校验下载链接都指向 GitHub Releases，避免漏改
  document.querySelectorAll('a[href*="github.com/jiangbyte/uterm/releases"]').forEach((link) => {
    link.setAttribute("href", RELEASES_URL);
  });

  // 2. 语言按钮作为自动识别之外的手动覆盖，并记住用户选择
  const langToggle = document.getElementById("lang-toggle");
  if (langToggle) {
    langToggle.addEventListener("click", () => {
      const nextLang = currentLang === "en" ? "zh" : "en";
      storeLanguage(nextLang);
      syncLanguageInUrl(nextLang);
      applyLanguage(nextLang);
    });
  }

  // 3. 未手动指定语言时，跟随浏览器语言偏好的变化
  window.addEventListener("languagechange", () => {
    if (!readStoredLanguage() && !readLanguageFromUrl()) {
      applyLanguage(detectBrowserLanguage());
    }
  });

  // 4. 小屏菜单开关，点导航后收起
  const menuToggle = document.getElementById("menu-toggle");
  const nav = document.getElementById("site-nav");
  if (menuToggle && nav) {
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

  // 5. 截图标签切换预览
  document.querySelectorAll(".preview-tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      showPreview(tab.getAttribute("data-shot"));
    });
  });

  // 6. 绑定滚动渐进显现、阅读进度与指针光效
  bindReveal();
  bindScrollEffects();
  bindPointerEffects();
}

applyLanguage(readLanguageFromUrl() || readStoredLanguage() || detectBrowserLanguage());
bindPage();
