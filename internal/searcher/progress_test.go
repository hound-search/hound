package searcher

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuilderCountsAndPercent(t *testing.T) {
	p := newBuilder(4)
	p.start("b")
	p.start("a")
	p.start("c")

	snap := p.Status()
	if snap.Total != 4 || snap.Completed != 0 || snap.Ready {
		t.Fatalf("initial snapshot wrong: %+v", snap)
	}
	if got := snap.InProgress; len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("in-progress should be sorted, got %v", got)
	}
	if snap.EtaSeconds != 0 {
		t.Fatalf("eta should be unknown before any repo completes, got %d", snap.EtaSeconds)
	}

	p.finish("a", true)
	snap = p.Status()
	if snap.Indexed != 1 || snap.Failed != 0 || snap.Completed != 1 || snap.Remaining != 3 {
		t.Fatalf("after one success: %+v", snap)
	}
	if snap.Percent != 25 {
		t.Fatalf("percent = %v, want 25", snap.Percent)
	}
	if len(snap.InProgress) != 2 {
		t.Fatalf("finished repo should leave in-progress, got %v", snap.InProgress)
	}

	p.finish("b", false)
	p.finish("c", true)
	snap = p.Status()
	if snap.Indexed != 2 || snap.Failed != 1 || snap.Completed != 3 || snap.Remaining != 1 {
		t.Fatalf("after three completions: %+v", snap)
	}
	if snap.Percent != 75 {
		t.Fatalf("percent = %v, want 75", snap.Percent)
	}
	if snap.Ready {
		t.Fatal("not ready before markReady")
	}

	p.markReady()
	snap = p.Status()
	if !snap.Ready {
		t.Fatalf("ready after markReady: %+v", snap)
	}
}

func TestBuilderPercentRounding(t *testing.T) {
	p := newBuilder(3)
	p.finish("a", true)
	if got := p.Status().Percent; got != 33.3 {
		t.Fatalf("percent = %v, want 33.3", got)
	}
	p.finish("b", true)
	if got := p.Status().Percent; got != 66.7 {
		t.Fatalf("percent = %v, want 66.7", got)
	}
}

func TestBuilderEmptyTotal(t *testing.T) {
	p := newBuilder(0)
	snap := p.Status()
	if snap.Percent != 0 || snap.Remaining != 0 {
		t.Fatalf("empty progress should report 0%%/0, got %+v", snap)
	}
	p.markReady()
	if got := p.Status().Percent; got != 100 {
		t.Fatalf("ready empty progress percent = %v, want 100", got)
	}
}

func TestBuilderEta(t *testing.T) {
	p := newBuilder(2)
	// Pretend one repo took ~10s of wall clock for the first completion.
	p.startedAt = time.Now().Add(-10 * time.Second)
	p.finish("a", true)

	snap := p.Status()
	if snap.EtaSeconds <= 0 {
		t.Fatalf("eta should be positive with 1 remaining at this rate, got %+v", snap)
	}
	// One remaining at the rate of one completion per ~10s is ~10s.
	if snap.EtaSeconds < 5 || snap.EtaSeconds > 15 {
		t.Fatalf("eta = %ds, want roughly 10s", snap.EtaSeconds)
	}

	p.markReady()
	if got := p.Status().EtaSeconds; got != 0 {
		t.Fatalf("eta should be omitted once ready, got %d", got)
	}
}

func TestBuilderSetTotal(t *testing.T) {
	p := newBuilder(0)
	p.setTotal(7)
	if got := p.Status().Total; got != 7 {
		t.Fatalf("total = %d, want 7", got)
	}
}

func TestBuilderNilReceiver(t *testing.T) {
	var p *Builder
	p.setTotal(3)
	p.start("a")
	p.finish("a", true)
	p.markReady()
	snap := p.Status()
	if snap.Ready || snap.Total != 0 || snap.InProgress == nil {
		t.Fatalf("nil snapshot should be a usable zero value: %+v", snap)
	}
}

func TestBuilderStatusJSON(t *testing.T) {
	p := newBuilder(2)
	p.start("a")
	p.finish("a", true)
	p.markReady()

	b, err := json.Marshal(p.Status())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ready", "total", "indexed", "failed", "completed", "remaining", "percent", "in-progress", "elapsed-ms"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("status JSON missing %q: %s", key, b)
		}
	}
	if decoded["ready"] != true || decoded["completed"] != float64(1) {
		t.Fatalf("unexpected status JSON: %s", b)
	}
	// In-progress must marshal as [] rather than null.
	p2 := newBuilder(1)
	b, err = json.Marshal(p2.Status())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"in-progress":[]`) {
		t.Fatalf("empty in-progress should be [], got %s", b)
	}
}
