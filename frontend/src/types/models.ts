export type TabKind = "vaults" | "sftp" | "snippets" | "terminal" | "newtab";

export type Host = {
  id: string;
  group_id: string;
  name: string;
  address: string;
  port: number;
  username: string;
  auth_type: string;
  private_key_path: string;
  remark: string;
  os_id: string;
  last_connected_at: string;
  has_password: boolean;
  has_passphrase: boolean;
};

export type HostGroup = {
  id: string;
  name: string;
  sort_order: number;
};

export type TabItem = {
  id: string;
  kind: TabKind | string;
  title: string;
  session_id: string;
  host_id: string;
  connecting?: boolean;
  connect_error?: string;
  connect_os_id?: string;
  connect_address?: string;
  connect_username?: string;
  connect_port?: number;
};

export type WindowState = {
  window_id: string;
  tabs: TabItem[];
  active_tab_id: string;
};

export type SettingsValues = {
  theme: string;
  language: string;
  terminal_font_size: number;
  terminal_font: string;
  editor_font_size: number;
  editor_font: string;
  editor_theme: string;
  editor_wrap: boolean;
  sftp_show_hidden: boolean;
  confirm_close: boolean;
};

export type FileEntry = {
  name: string;
  path: string;
  size: number;
  mode: string;
  is_dir: boolean;
  mod_time: string;
};

export type Snippet = {
  id: string;
  name: string;
  command: string;
  remark: string;
  auto_run: boolean;
};

export type HostKeyPrompt = {
  prompt_id: string;
  host_id: string;
  address: string;
  port: number;
  fingerprint: string;
  key_type: string;
  mismatch: boolean;
};
