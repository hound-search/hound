package searcher

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestProgressCountsAndPercent(t *testing.T) {
	p := NewProgress(4)
	p.Start("b")
	p.Start("a")
	p.Start("c")

	snap := p.Snapshot()
	if snap.Total != 4 || snap.Completed != 0 || snap.Ready {
		t.Fatalf("initial snapshot wrong: %+v", snap)
	}
	if got := snap.InProgress; len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("in-progress should be sorted, got %v", got)
	}
	if snap.EtaSeconds != 0 {
		t.Fatalf("eta should be unknown before any repo completes, got %d", snap.EtaSeconds)
	}

	p.Finish("a", true)
	snap = p.Snapshot()
	if snap.Indexed != 1 || snap.Failed != 0 || snap.Completed != 1 || snap.Remaining != 3 {
		t.Fatalf("after one success: %+v", snap)
	}
	if snap.Percent != 25 {
		t.Fatalf("percent = %v, want 25", snap.Percent)
	}
	if len(snap.InProgress) != 2 {
		t.Fatalf("finished repo should leave in-progress, got %v", snap.InProgress)
	}

	p.Finish("b", false)
	p.Finish("c", true)
	snap = p.Snapshot()
	if snap.Indexed != 2 || snap.Failed != 1 || snap.Completed != 3 || snap.Remaining != 1 {
		t.Fatalf("after three completions: %+v", snap)
	}
	if snap.Percent != 75 {
		t.Fatalf("percent = %v, want 75", snap.Percent)
	}
	if snap.Ready {
		t.Fatal("not ready before MarkReady")
	}

	p.MarkReady()
	snap = p.Snapshot()
	if !snap.Ready {
		t.Fatalf("ready after MarkReady: %+v", snap)
	}
}

func TestProgressPercentRounding(t *testing.T) {
	p := NewProgress(3)
	p.Finish("a", true)
	if got := p.Snapshot().Percent; got != 33.3 {
		t.Fatalf("percent = %v, want 33.3", got)
	}
	p.Finish("b", true)
	if got := p.Snapshot().Percent; got != 66.7 {
		t.Fatalf("percent = %v, want 66.7", got)
	}
}

func TestProgressEmptyTotal(t *testing.T) {
	p := NewProgress(0)
	snap := p.Snapshot()
	if snap.Percent != 0 || snap.Remaining != 0 {
		t.Fatalf("empty progress should report 0%%/0, got %+v", snap)
	}
	p.MarkReady()
	if got := p.Snapshot().Percent; got != 100 {
		t.Fatalf("ready empty progress percent = %v, want 100", got)
	}
}

func TestProgressEta(t *testing.T) {
	p := NewProgress(2)
	// Pretend one repo took ~10s of wall clock for the first completion.
	p.startedAt = time.Now().Add(-10 * time.Second)
	p.Finish("a", true)

	snap := p.Snapshot()
	if snap.EtaSeconds <= 0 {
		t.Fatalf("eta should be positive with 1 remaining at this rate, got %+v", snap)
	}
	// One remaining at the rate of one completion per ~10s is ~10s.
	if snap.EtaSeconds < 5 || snap.EtaSeconds > 15 {
		t.Fatalf("eta = %ds, want roughly 10s", snap.EtaSeconds)
	}

	p.MarkReady()
	if got := p.Snapshot().EtaSeconds; got != 0 {
		t.Fatalf("eta should be omitted once ready, got %d", got)
	}
}

func TestProgressSetTotal(t *testing.T) {
	p := NewProgress(0)
	p.SetTotal(7)
	if got := p.Snapshot().Total; got != 7 {
		t.Fatalf("total = %d, want 7", got)
	}
}

func TestProgressNilReceiver(t *testing.T) {
	var p *Progress
	p.SetTotal(3)
	p.Start("a")
	p.Finish("a", true)
	p.MarkReady()
	snap := p.Snapshot()
	if snap.Ready || snap.Total != 0 || snap.InProgress == nil {
		t.Fatalf("nil snapshot should be a usable zero value: %+v", snap)
	}
}

func TestProgressSnapshotJSON(t *testing.T) {
	p := NewProgress(2)
	p.Start("a")
	p.Finish("a", true)
	p.MarkReady()

	b, err := json.Marshal(p.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ready", "total", "indexed", "failed", "completed", "remaining", "percent", "in-progress", "elapsed-ms"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("snapshot JSON missing %q: %s", key, b)
		}
	}
	if decoded["ready"] != true || decoded["completed"] != float64(1) {
		t.Fatalf("unexpected snapshot JSON: %s", b)
	}
	// In-progress must marshal as [] rather than null.
	p2 := NewProgress(1)
	b, err = json.Marshal(p2.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"in-progress":[]`) {
		t.Fatalf("empty in-progress should be [], got %s", b)
	}
}
