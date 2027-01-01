package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMonitorSampleIdempotentAndPrune(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "uterm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	row := MonitorSample{
		HostID:      "local",
		Kind:        "host",
		CollectedAt: time.Now().Format(time.RFC3339),
		CPUPercent:  11,
		Payload:     "{}",
	}
	if err := st.InsertMonitorSamples([]MonitorSample{row, row}); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListMonitorSamples("local", "host", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 sample, got %d", len(list))
	}
	old := row
	old.CollectedAt = time.Now().Add(-48 * time.Hour).Format(time.RFC3339)
	old.RemoteSeq = 2
	if err := st.InsertMonitorSamples([]MonitorSample{old}); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneMonitorSamples(); err != nil {
		t.Fatal(err)
	}
	list, err = st.ListMonitorSamples("local", "host", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("after prune want 1, got %d", len(list))
	}
}
