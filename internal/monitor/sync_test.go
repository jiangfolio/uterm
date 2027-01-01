package monitor

import "testing"

func TestShouldRewindCursor(t *testing.T) {
	if shouldRewindCursor(100, 0, "0.1.7") {
		t.Fatal("empty remote seq must wait for the first new sample")
	}
	if shouldRewindCursor(100, 80, "") {
		t.Fatal("missing version must not rewind")
	}
	if !shouldRewindCursor(100, 3, "0.1.7") {
		t.Fatal("rewound remote seq should reset cursor")
	}
	if shouldRewindCursor(100, 100, "0.1.7") || shouldRewindCursor(100, 120, "0.1.7") {
		t.Fatal("caught-up cursor must stay")
	}
}
