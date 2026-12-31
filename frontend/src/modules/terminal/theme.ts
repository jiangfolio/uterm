import type { ITheme } from "@xterm/xterm";

/** 终端黑色主题：黑底、浅色正文，并给出完整 16 色，保证 ls/git 等输出上色。 */
export const terminalTheme: ITheme = {
  background: "#000000",
  foreground: "#e6edf3",
  cursor: "#e6edf3",
  cursorAccent: "#000000",
  selectionBackground: "#3a3d41",
  selectionForeground: "#ffffff",
  selectionInactiveBackground: "#3a3d41",
  black: "#484f58",
  red: "#ff7b72",
  green: "#3fb950",
  yellow: "#d29922",
  blue: "#58a6ff",
  magenta: "#bc8cff",
  cyan: "#39c5cf",
  white: "#b1bac4",
  brightBlack: "#6e7681",
  brightRed: "#ffa198",
  brightGreen: "#56d364",
  brightYellow: "#e3b341",
  brightBlue: "#79c0ff",
  brightMagenta: "#d2a8ff",
  brightCyan: "#56d4dd",
  brightWhite: "#f0f6fc",
};
