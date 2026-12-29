import { Stream } from "@wailsio/runtime";

const FrameData = 1;
const FrameResize = 2;
const FrameAttach = 3;

type DataHandler = (sessionId: string, payload: Uint8Array) => void;

let socket: ReturnType<typeof Stream> | null = null;
const handlers = new Set<DataHandler>();
const pending: Uint8Array[] = [];

/** 编码多路复用帧，与 Go 端 session.EncodeFrame 对齐。 */
function encodeFrame(kind: number, sessionId: string, payload: Uint8Array) {
  const id = new TextEncoder().encode(sessionId);
  const buf = new Uint8Array(3 + id.length + payload.length);
  buf[0] = kind;
  buf[1] = (id.length >> 8) & 0xff;
  buf[2] = id.length & 0xff;
  buf.set(id, 3);
  buf.set(payload, 3 + id.length);
  return buf;
}

/** 解码终端流帧。 */
function decodeFrame(raw: ArrayBuffer) {
  const bytes = new Uint8Array(raw);
  if (bytes.length < 3) {
    return null;
  }
  const idLen = (bytes[1] << 8) | bytes[2];
  if (idLen <= 0 || 3 + idLen > bytes.length) {
    return null;
  }
  const sessionId = new TextDecoder().decode(bytes.slice(3, 3 + idLen));
  return { kind: bytes[0], sessionId, payload: bytes.slice(3 + idLen) };
}

function send(frame: Uint8Array) {
  if (!socket || socket.readyState !== socket.OPEN) {
    pending.push(frame);
    return;
  }
  socket.send(frame);
}

/** 连接当前窗口的终端流。 */
export function connectTerminalStream() {
  if (socket) {
    return;
  }
  socket = Stream("terminal");
  socket.binaryType = "arraybuffer";
  socket.onopen = () => {
    while (pending.length) {
      const item = pending.shift();
      if (item) {
        socket?.send(item);
      }
    }
  };
  socket.onmessage = (ev: MessageEvent) => {
    const raw = ev.data instanceof ArrayBuffer ? ev.data : null;
    if (!raw) {
      return;
    }
    const frame = decodeFrame(raw);
    if (!frame || frame.kind !== FrameData) {
      return;
    }
    handlers.forEach((handler) => handler(frame.sessionId, frame.payload));
  };
}

/** 订阅终端输出。 */
export function onTerminalData(handler: DataHandler) {
  handlers.add(handler);
  return () => handlers.delete(handler);
}

/** 将会话挂到当前窗口并回放缓冲。 */
export function attachSession(sessionId: string) {
  send(encodeFrame(FrameAttach, sessionId, new Uint8Array()));
}

/** 发送终端输入。 */
export function sendTerminalInput(sessionId: string, data: string) {
  send(encodeFrame(FrameData, sessionId, new TextEncoder().encode(data)));
}

/** 同步终端尺寸。 */
export function resizeTerminal(sessionId: string, cols: number, rows: number) {
  const payload = new Uint8Array([
    (cols >> 8) & 0xff,
    cols & 0xff,
    (rows >> 8) & 0xff,
    rows & 0xff,
  ]);
  send(encodeFrame(FrameResize, sessionId, payload));
}
