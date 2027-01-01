import * as HostAPI from "../../bindings/uterm/internal/host/service";
import * as SettingsAPI from "../../bindings/uterm/internal/settings/service";
import * as TerminalAPI from "../../bindings/uterm/internal/terminal/service";
import * as SftpAPI from "../../bindings/uterm/internal/sftp/service";
import * as SnippetAPI from "../../bindings/uterm/internal/snippet/service";
import * as AgentAPI from "../../bindings/uterm/internal/agent/service";
import * as UpdateAPI from "../../bindings/uterm/internal/update/service";
import * as WindowAPI from "../../bindings/uterm/internal/window/service";
import * as MonitorAPI from "../../bindings/uterm/internal/monitor/service";
import * as DockerAPI from "../../bindings/uterm/internal/docker/service";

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
/** Agent 配置与对话接口。 */
export const agentApi = AgentAPI;
/** 窗口与标签接口。 */
export const windowApi = WindowAPI;
/** 版本与 GitHub 更新检查接口。 */
export const updateApi = UpdateAPI;
/** 遥测监控接口。 */
export const monitorApi = MonitorAPI;
/** Docker 管理接口。 */
export const dockerApi = DockerAPI;
