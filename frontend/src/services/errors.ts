import { i18n } from "@/i18n";

const exactKeys: Record<string, string> = {
  "无法申请远程 PTY": "terminal.ptyFailed",
  "无法创建 SSH 会话": "terminal.sshSessionFailed",
  "无法启动远程 shell": "terminal.shellFailed",
  "无法启动本地终端": "terminal.localFailed",
  "无法读取主机凭据": "terminal.secretFailed",
  "未保存密码，请先编辑主机": "terminal.passwordMissing",
  "没有可用的 SSH 认证方式": "terminal.authMissing",
  "未指定私钥路径": "terminal.keyPathMissing",
  "无法读取私钥文件": "terminal.keyReadFailed",
  "无法解析私钥": "terminal.keyParseFailed",
  "已拒绝主机指纹": "terminal.hostKeyRejected",
  主机不存在: "terminal.hostMissing",
};

/** 把后端中文错误转成当前界面语言；未知文案原样返回。 */
export function translateError(message: string, fallback = "") {
  const text = String(message || "").trim();
  if (!text) {
    return fallback;
  }
  const key = exactKeys[text];
  if (key) {
    return i18n.global.t(key);
  }
  if (text.startsWith("SSH 连接失败:")) {
    return i18n.global.t("terminal.sshFailed", { detail: text.slice("SSH 连接失败:".length).trim() });
  }
  return text;
}
