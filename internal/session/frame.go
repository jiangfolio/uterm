package session

import (
	"encoding/binary"
	"fmt"
)

const (
	FrameData   byte = 1
	FrameResize byte = 2
	FrameAttach byte = 3
)

// EncodeFrame 编码多路复用帧：类型 + 会话 ID + 载荷。
func EncodeFrame(kind byte, sessionID string, payload []byte) []byte {
	id := []byte(sessionID)
	buf := make([]byte, 3+len(id)+len(payload))
	buf[0] = kind
	binary.BigEndian.PutUint16(buf[1:3], uint16(len(id)))
	copy(buf[3:], id)
	copy(buf[3+len(id):], payload)
	return buf
}

// DecodeFrame 解码多路复用帧。
func DecodeFrame(raw []byte) (byte, string, []byte, error) {
	if len(raw) < 3 {
		return 0, "", nil, fmt.Errorf("帧长度无效")
	}
	idLen := int(binary.BigEndian.Uint16(raw[1:3]))
	if idLen <= 0 || 3+idLen > len(raw) {
		return 0, "", nil, fmt.Errorf("会话标识无效")
	}
	return raw[0], string(raw[3 : 3+idLen]), raw[3+idLen:], nil
}
