package searcher

import (
	"math"
	"sort"
	"sync"
	"time"

	"github.com/hound-search/hound/internal/config"
)

// Builder tracks the initial indexing of all configured repositories.
//
// It is written by the goroutines building indexes in Build and read by
// the HTTP server, so it is safe for concurrent use. All methods are
// no-ops on a nil *Builder so callers that do not care about progress
// do not need to special-case it.
type Builder struct {
	cfg *config.Config

	mu         sync.Mutex
	total      int
	indexed    int
	failed     int
	inFlight   map[string]bool
	startedAt  time.Time
	finishedAt time.Time
	ready      bool
}

// Status is a point-in-time view of a Builder, suitable for serving
// as JSON from the status endpoint.
type Status struct {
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

// MakeAll creates a Builder for the repositories in cfg. It does not
// build any searchers; call Build for that.
func MakeAll(cfg *config.Config) *Builder {
	b := newBuilder(len(cfg.Repos))
	b.cfg = cfg
	return b
}

func newBuilder(total int) *Builder {
	return &Builder{
		total:     total,
		inFlight:  map[string]bool{},
		startedAt: time.Now(),
	}
}

// setTotal updates the expected number of repositories. Build calls
// this so a Builder created before the config was loaded (e.g. by the
// web server) still reports the right total.
func (b *Builder) setTotal(total int) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.total = total
}

// start records that indexing of the named repository has begun.
func (b *Builder) start(name string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.inFlight == nil {
		b.inFlight = map[string]bool{}
	}
	b.inFlight[name] = true
}

// finish records that indexing of the named repository has ended,
// successfully or not.
func (b *Builder) finish(name string, success bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.inFlight, name)
	if success {
		b.indexed++
	} else {
		b.failed++
	}
}

// markReady records that the initial index build is over: search can
// begin on whatever was indexed successfully. Called once by Build
// after every repository has either succeeded or failed.
func (b *Builder) markReady() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ready = true
	b.finishedAt = time.Now()
}

// Status returns the current state of the initial index build.
func (b *Builder) Status() *Status {
	if b == nil {
		return &Status{InProgress: []string{}}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	completed := b.indexed + b.failed
	remaining := b.total - completed
	if remaining < 0 {
		remaining = 0
	}

	percent := 0.0
	if b.total > 0 {
		percent = math.Round(1000*float64(completed)/float64(b.total)) / 10
	} else if b.ready {
		percent = 100
	}

	end := time.Now()
	if b.ready {
		end = b.finishedAt
	}
	elapsed := end.Sub(b.startedAt)
	if elapsed < 0 {
		elapsed = 0
	}

	var etaSeconds int64
	if !b.ready && completed > 0 && remaining > 0 && elapsed > 0 {
		etaSeconds = elapsed.Milliseconds() * int64(remaining) / int64(completed) / 1000
	}

	inProgress := make([]string, 0, len(b.inFlight))
	for name := range b.inFlight {
		inProgress = append(inProgress, name)
	}
	sort.Strings(inProgress)

	return &Status{
		Ready:      b.ready,
		Total:      b.total,
		Indexed:    b.indexed,
		Failed:     b.failed,
		Completed:  completed,
		Remaining:  remaining,
		Percent:    percent,
		InProgress: inProgress,
		ElapsedMs:  elapsed.Milliseconds(),
		EtaSeconds: etaSeconds,
	}
}
