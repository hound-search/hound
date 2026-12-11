package searcher

import (
	"math"
	"sort"
	"sync"
	"time"
)

// Progress tracks the initial indexing of all configured repositories.
//
// It is written by the goroutines building indexes in MakeAll and read by
// the HTTP server, so it is safe for concurrent use. All methods are
// no-ops on a nil *Progress so callers that do not care about progress
// do not need to special-case it.
type Progress struct {
	mu         sync.Mutex
	total      int
	indexed    int
	failed     int
	inFlight   map[string]bool
	startedAt  time.Time
	finishedAt time.Time
	ready      bool
}

// Snapshot is a point-in-time view of Progress, suitable for serving
// as JSON from the status endpoint.
type Snapshot struct {
	Ready      bool     `json:"ready"`
	Total      int      `json:"total"`
	Indexed    int      `json:"indexed"`
	Failed     int      `json:"failed"`
	Completed  int      `json:"completed"`
	Remaining  int      `json:"remaining"`
	Percent    float64  `json:"percent"`
	InProgress []string `json:"in-progress"`
	ElapsedMs  int64    `json:"elapsed-ms"`
	// EtaSeconds is a rough estimate of the time needed to finish the
	// remaining repositories at the current completion rate. It is
	// omitted when no repository has completed yet, so there is no
	// rate to extrapolate from.
	EtaSeconds int64 `json:"eta-seconds,omitempty"`
}

// NewProgress creates a Progress that expects total repositories to be
// indexed. The clock starts now, when the first snapshot is taken the
// elapsed time is measured from here.
func NewProgress(total int) *Progress {
	return &Progress{
		total:     total,
		inFlight:  map[string]bool{},
		startedAt: time.Now(),
	}
}

// SetTotal updates the expected number of repositories. MakeAll calls
// this so a Progress created before the config was loaded (e.g. by the
// web server) still reports the right total.
func (p *Progress) SetTotal(total int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total = total
}

// Start records that indexing of the named repository has begun.
func (p *Progress) Start(name string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inFlight == nil {
		p.inFlight = map[string]bool{}
	}
	p.inFlight[name] = true
}

// Finish records that indexing of the named repository has ended,
// successfully or not.
func (p *Progress) Finish(name string, success bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.inFlight, name)
	if success {
		p.indexed++
	} else {
		p.failed++
	}
}

// MarkReady records that the initial index build is over: search can
// begin on whatever was indexed successfully. Called once by MakeAll
// after every repository has either succeeded or failed.
func (p *Progress) MarkReady() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ready = true
	p.finishedAt = time.Now()
}

// Snapshot returns the current state of the initial index build.
func (p *Progress) Snapshot() Snapshot {
	if p == nil {
		return Snapshot{InProgress: []string{}}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	completed := p.indexed + p.failed
	remaining := p.total - completed
	if remaining < 0 {
		remaining = 0
	}

	percent := 0.0
	if p.total > 0 {
		percent = math.Round(1000*float64(completed)/float64(p.total)) / 10
	} else if p.ready {
		percent = 100
	}

	end := time.Now()
	if p.ready {
		end = p.finishedAt
	}
	elapsed := end.Sub(p.startedAt)
	if elapsed < 0 {
		elapsed = 0
	}

	var etaSeconds int64
	if !p.ready && completed > 0 && remaining > 0 && elapsed > 0 {
		etaSeconds = elapsed.Milliseconds() * int64(remaining) / int64(completed) / 1000
	}

	inProgress := make([]string, 0, len(p.inFlight))
	for name := range p.inFlight {
		inProgress = append(inProgress, name)
	}
	sort.Strings(inProgress)

	return Snapshot{
		Ready:      p.ready,
		Total:      p.total,
		Indexed:    p.indexed,
		Failed:     p.failed,
		Completed:  completed,
		Remaining:  remaining,
		Percent:    percent,
		InProgress: inProgress,
		ElapsedMs:  elapsed.Milliseconds(),
		EtaSeconds: etaSeconds,
	}
}
