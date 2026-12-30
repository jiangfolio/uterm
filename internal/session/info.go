package session

// Info 会话只读摘要，供 Agent 判断当前终端状态。
type Info struct {
	ID        string
	Kind      string
	HostID    string
	Title     string
	Connected bool
	HasSSH    bool
}

// Lookup 读取会话摘要；会话不存在时返回 false。
func (m *Manager) Lookup(id string) (Info, bool) {
	sess, ok := m.Get(id)
	if !ok || sess == nil {
		return Info{}, false
	}
	sess.mu.Lock()
	closed := sess.closed
	client := sess.client
	sess.mu.Unlock()
	return Info{
		ID:        sess.ID,
		Kind:      sess.Kind,
		HostID:    sess.HostID,
		Title:     sess.Title,
		Connected: !closed,
		HasSSH:    client != nil && !closed,
	}, true
}
