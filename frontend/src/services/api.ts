import * as HostAPI from "../../bindings/uterm/internal/host/service";
import * as SettingsAPI from "../../bindings/uterm/internal/settings/service";
import * as TerminalAPI from "../../bindings/uterm/internal/terminal/service";
import * as SftpAPI from "../../bindings/uterm/internal/sftp/service";
import * as SnippetAPI from "../../bindings/uterm/internal/snippet/service";
import * as WindowAPI from "../../bindings/uterm/internal/window/service";

/** 主机与分组接口。 */
export const hostsApi = HostAPI;
/** 设置接口。 */
export const settingsApi = SettingsAPI;
/** 终端接口。 */
export const terminalApi = TerminalAPI;
/** SFTP 接口。 */
export const sftpApi = SftpAPI;
/** 脚本片段接口。 */
export const snippetApi = SnippetAPI;
/** 窗口与标签接口。 */
export const windowApi = WindowAPI;
