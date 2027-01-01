package remote

import (
	"sync"
	"testing"
)

func TestRunSSHRejectsUnauthenticatedClient(t *testing.T) {
	if _, err := RunSSH(nil, "uname -a", 0); err == nil {
		t.Fatal("nil SSH client must be rejected")
	}
}

func TestLockedBufferConcurrentWrite(t *testing.T) {
	// 1. 模拟 SSH 同时拷贝 stdout 和 stderr
	// 2. 并发写入后内容必须完整，不能丢字节
	var buf lockedBuffer
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := buf.Write([]byte("ok")); err != nil {
				t.Errorf("write: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := buf.String(); len(got) != 64 {
		t.Fatalf("combined output lost data, got %q", got)
	}
}

func TestShellQuoteAndValidID(t *testing.T) {
	if got := ShellQuote("a'b"); got != `'a'"'"'b'` {
		t.Fatalf("ShellQuote = %q", got)
	}
	if !ValidID("acoj-admin") || ValidID("a;rm") || ValidID("") {
		t.Fatal("ValidID rejected or accepted wrong values")
	}
	if !ValidImage("mysql:9.2.0") || ValidImage("mysql;id") {
		t.Fatal("ValidImage rejected or accepted wrong values")
	}
	if !ValidHostID("abc123") || ValidHostID("../x") {
		t.Fatal("ValidHostID rejected or accepted wrong values")
	}
}

func TestClassifySudoError(t *testing.T) {
	if err := ClassifySudoError("sudo: a password is required", nil, true); err == nil || err.Error() != "需要sudo密码" {
		t.Fatalf("password required = %v", err)
	}
	if err := ClassifySudoError("Sorry, try again.", nil, false); err == nil || err.Error() != "密码错误" {
		t.Fatalf("bad password = %v", err)
	}
}
