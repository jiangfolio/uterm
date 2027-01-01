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
  传输校验失败: "sftp.hashMismatch",
  不能传输文件夹: "sftp.folderTransfer",
  只能传输普通文件: "sftp.regularOnly",
  上传失败: "sftp.uploadFailed",
  下载失败: "sftp.downloadFailed",
  上传大小不一致: "sftp.sizeMismatch",
  下载大小不一致: "sftp.sizeMismatch",
  本地文件在传输前发生变化: "sftp.sourceChanged",
  无法计算本地文件哈希: "sftp.hashFailed",
  无法校验远端文件: "sftp.hashFailed",
  无法校验本地文件: "sftp.hashFailed",
  无法写入远端临时文件: "sftp.tempFailed",
  无法写入本地临时文件: "sftp.tempFailed",
  无法替换远端文件: "sftp.replaceFailed",
  无法替换本地文件: "sftp.replaceFailed",
  不能覆盖本地目录: "sftp.overwriteDir",
  目标类型冲突: "sftp.typeConflict",
  传输路径无效: "sftp.pathInvalid",
  传输已取消: "sftp.transferCancelled",
  无法读取本地目录: "sftp.localReadFailed",
  无法读取远端目录: "sftp.remoteReadFailed",
  "SFTP 未连接": "sftp.notConnected",
  本地路径无效: "sftp.localPathInvalid",
  本地文件不存在: "sftp.localMissing",
  远端文件不存在: "sftp.remoteMissing",
  无法读取本地文件: "sftp.localReadFailed",
  无法读取远端文件: "sftp.remoteReadFailed",
  无法保存本地文件: "sftp.localSaveFailed",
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
