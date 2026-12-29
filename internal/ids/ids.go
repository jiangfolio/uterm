package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New 生成随机十六进制 ID，避免把自增主键暴露给前端。
func New() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}
