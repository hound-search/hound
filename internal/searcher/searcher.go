package searcher

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kellegous/poop"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"golang.org/x/sync/errgroup"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/index"
)

var (
	searchRepoDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "hound_search_repo_duration_seconds",
		Help: "Time spent searching one repository index in seconds.",
	}, []string{"repository"})
	searchRepoFilesOpened = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "hound_search_repo_files_opened",
		Help:    "Number of files opened during one successful search of a repository index.",
		Buckets: prometheus.ExponentialBuckets(1, 2, 10),
	}, []string{"repository"})
	indexBuildDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "hound_search_index_build_duration_seconds",
		Help:    "Time spent attempting to build a repository search index in seconds.",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 5, 10, 30, 60, 300, 900},
	}, []string{"repository"})
	indexBuildFilesIndexed = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "hound_search_index_build_files_indexed",
		Help:    "Number of files included in a successfully built repository search index.",
		Buckets: []float64{0, 1, 10, 100, 1_000, 10_000, 100_000, 1_000_000},
	}, []string{"repository"})
)

type Searcher struct {
	repoName string
	idx      *index.Index
	lck      sync.RWMutex
	Repo     *config.Repo

	// The channel is used to request updates from the API and
	// to signal that it is ok for searchers to begin polling.
	// It has a buffer size of 1 to allow at most one pending
	// update at a time.
	updateCh chan time.Time

	shutdownRequested atomic.Bool
	shutdownCh        chan empty
	doneCh            chan empty
}

type empty struct{}
type limiter chan bool

/**
 * Holds a set of IndexRefs that were found in the dbpath at startup,
 * these indexes can be 'claimed' and re-used by newly created searchers.
 */
type foundRefs struct {
	refs    []*index.IndexRef
	claimed map[*index.IndexRef]bool
	lock    sync.Mutex
}

func makeLimiter(n int) limiter {
	return limiter(make(chan bool, n))
}

func (l limiter) Acquire() {
	l <- true
}

func (l limiter) Release() {
	<-l
}

func samePatterns(saved []string, current []*regexp.Regexp) bool {
	return slices.EqualFunc(saved, current, func(pattern string, re *regexp.Regexp) bool {
		return pattern == re.String()
	})
}

// Claim an index for exclusive reuse by one searcher, or return nil if no
// unclaimed index matches the repository URL, revision and path patterns.
func (r *foundRefs) claim(repo *config.Repo, rev string) *index.IndexRef {
	r.lock.Lock()
	defer r.lock.Unlock()
	for _, ref := range r.refs {
		if !r.claimed[ref] && ref.Url == repo.Url && ref.Rev == rev &&
			samePatterns(ref.IncludePatterns, repo.Include) &&
			samePatterns(ref.ExcludePatterns, repo.Exclude) {
			r.claimed[ref] = true
			return ref
		}
	}
	return nil
}

/**
 * Delete the directorires associated with all IndexRefs that were
 * found in the dbpath but were not claimed during startup.
 */
func (r *foundRefs) removeUnclaimed() error {
	r.lock.Lock()
	defer r.lock.Unlock()

	for _, ref := range r.refs {
		if r.claimed[ref] {
			continue
		}

		if err := ref.Remove(); err != nil {
			return err
		}
	}
	return nil
}

// Perform atomic swap of index in the searcher so that the new
// index is made "live".
func (s *Searcher) swapIndexes(idx *index.Index) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	oldIdx := s.idx
	s.idx = idx

	return oldIdx.Destroy()
}

// Perform a basic search on the current index using the supplied pattern
// and the options.
//
// TODO(knorton): pat should really just be a part of SearchOptions
func (s *Searcher) Search(pat string, opt *index.SearchOptions) (*index.SearchResponse, error) {
	return s.SearchContext(context.Background(), pat, opt)
}

// SearchContext searches the current index and checks for cancellation during the scan.
func (s *Searcher) SearchContext(ctx context.Context, pat string, opt *index.SearchOptions) (res *index.SearchResponse, err error) {
	timer := prometheus.NewTimer(searchRepoDuration.WithLabelValues(s.repoName))
	defer func() {
		timer.ObserveDuration()
		if err == nil && res != nil {
			searchRepoFilesOpened.WithLabelValues(s.repoName).Observe(float64(res.FilesOpened))
		}
	}()

	s.lck.RLock()
	defer s.lck.RUnlock()
	return s.idx.SearchContext(ctx, pat, opt)
}

// Rev returns the revision the current index was built from.
func (s *Searcher) Rev() string {
	s.lck.RLock()
	defer s.lck.RUnlock()
	return s.idx.Ref.Rev
}

// IndexedAt returns when the current index was built.
func (s *Searcher) IndexedAt() time.Time {
	s.lck.RLock()
	defer s.lck.RUnlock()
	return s.idx.Ref.Time
}

// Files returns the names of every file in the current index.
func (s *Searcher) Files() []string {
	s.lck.RLock()
	defer s.lck.RUnlock()
	return s.idx.Files()
}

// ReadFile returns an indexed file's contents as of the current index.
func (s *Searcher) ReadFile(name string) ([]byte, error) {
	s.lck.RLock()
	defer s.lck.RUnlock()
	return s.idx.ReadFile(name)
}

// ReadExcludedFiles returns the excluded files and revision from the same index.
func (s *Searcher) ReadExcludedFiles() ([]index.ExcludedFile, string, error) {
	s.lck.RLock()
	defer s.lck.RUnlock()
	files, err := s.idx.ReadExcludedFiles()
	return files, s.idx.Ref.Rev, poop.Chain(err)
}

// Triggers an immediate poll of the repository.
func (s *Searcher) Update() bool {
	if !s.Repo.PushUpdatesEnabled() {
		return false
	}

	// schedule an update if one is not already scheduled
	select {
	case s.updateCh <- time.Now():
	default:
		// don't wait to enqueue another update
	}

	return true
}

// Shut down the searcher cleanly, waiting for any indexing operations to complete.
func (s *Searcher) Stop() {
	// The update loop may be awake for another reason (a poll or a pushed
	// update) when it reads this flag, so it has to be atomic.
	s.shutdownRequested.Store(true)
	select {
	case s.shutdownCh <- empty{}:
	default:
	}
}

// Close stops the searcher and releases its index. Use it where a searcher
// is created directly (tests, embedders) and its files must be released,
// e.g. before removing the dbpath.
func (s *Searcher) Close() error {
	s.Stop()
	s.Wait()
	s.lck.Lock()
	defer s.lck.Unlock()
	return s.idx.Close()
}

// Blocks until the searcher's associated goroutine is stopped.
func (s *Searcher) Wait() {
	<-s.doneCh
}

func (s *Searcher) completeShutdown() {
	close(s.doneCh)
}

// Wait for either the delay period to expire or an update request to
// arrive. Note that an empty delay will result in an infinite timeout.
func (s *Searcher) waitForUpdate(delay time.Duration) {
	var tch <-chan time.Time
	if delay.Nanoseconds() > 0 {
		tch = time.After(delay)
	}

	// wait for a timeout, the update channel signal, or a shutdown request
	select {
	case <-s.updateCh:
	case <-tch:
	case <-s.shutdownCh:
	}
}

// Signal the searcher that it is ok to begin polling the repository.
func (s *Searcher) begin() {
	s.updateCh <- time.Now()
}

// Generate a new index directory in the dbpath. The names are based
// on pseudo-randomness with a time-based seed. It is called from the
// concurrent indexer goroutines, so access to rng must be serialized.
var nextIndexDir = newIndexDirSeq()

func newIndexDirSeq() func(string) string {
	var lck sync.Mutex
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	return func(dbpath string) string {
		lck.Lock()
		defer lck.Unlock()
		r := uint64(rng.Uint32())<<32 | uint64(rng.Uint32())
		return filepath.Join(dbpath, fmt.Sprintf("idx-%08x", r))
	}
}

// Read the refs associated with each of the index dirs
// in the given dbpath.
func findExistingRefs(dbpath string) (*foundRefs, error) {
	dirs, err := filepath.Glob(filepath.Join(dbpath, "idx-*"))
	if err != nil {
		return nil, err
	}

	var refs []*index.IndexRef
	for _, dir := range dirs {
		r, _ := index.Read(dir)
		refs = append(refs, r)
	}

	return &foundRefs{
		refs:    refs,
		claimed: map[*index.IndexRef]bool{},
	}, nil
}

// Simply prints out statistics about the heap. When hound rebuilds a new
// index it will expand the heap with a decent amount of garbage. This is
// helpful to ensure the heap growth looks sane.
func reportOnMemory() {
	var ms runtime.MemStats

	// Print out interesting heap info.
	runtime.ReadMemStats(&ms)
	fmt.Printf("HeapInUse = %0.2f\n", float64(ms.HeapInuse)/1e6)
	fmt.Printf("HeapIdle  = %0.2f\n", float64(ms.HeapIdle)/1e6)
}

// Utility function for producing a hex encoded sha1 hash for a string.
func hashFor(name string) string {
	h := sha1.New()
	_, _ = h.Write([]byte(name))
	return hex.EncodeToString(h.Sum(nil))
}

// Build makes a searcher for each repo in the Config. This function kind of has
// a notion of partial errors. First, if the error returned is non-nil then a
// fatal error has occurred and no other return values are valid. If an error
// occurs that is specific to a particular searcher, that searcher will not be
// present in the searcher map and will have an error entry in the error map.
//
// The Builder is updated as each repo finishes indexing and is marked
// ready once every repo has succeeded or failed. It may be shared with
// the web server so progress can be polled over HTTP while indexes are
// still building.
func (b *Builder) Build() (map[string]*Searcher, map[string]error, error) {
	errs := map[string]error{}
	searchers := map[string]*Searcher{}

	cfg := b.cfg
	n := len(cfg.Repos)
	b.setTotal(n)

	refs, err := findExistingRefs(cfg.DbPath)
	if err != nil {
		return nil, nil, err
	}

	vcsDirs, err := findExistingVCSDirs(cfg.DbPath)
	if err != nil {
		return nil, nil, poop.Chain(err)
	}
	caches := make(map[string]repoCache, n)
	for name, repo := range cfg.Repos {
		cache := prepareCache(cfg.DbPath, repo)
		caches[name] = cache
		vcsDirs.claim(cache.dir)
	}

	limit := cfg.MaxConcurrentIndexers
	if limit < 0 || (limit == 0 && n > 0) {
		return nil, nil, fmt.Errorf("max-concurrent-indexers must be positive: got %d", limit)
	}

	// The group limits startup builds; the limiter is for later reindexing.
	lim := makeLimiter(limit)
	var group errgroup.Group
	group.SetLimit(limit)
	var resultsMu sync.Mutex

	log.Printf("Building indexes for %d repositories...", n)

	for name, repo := range cfg.Repos {
		group.Go(func() error {
			b.start(name)
			s, err := newSearcher(cfg.DbPath, name, repo, caches[name], refs, lim)

			resultsMu.Lock()
			defer resultsMu.Unlock()
			b.finish(name, err == nil)
			snap := b.Status()
			if err != nil {
				log.Printf("Failed to index %s (%d/%d, %.1f%%): %v", name, snap.Completed, snap.Total, snap.Percent, err)
				errs[name] = err
			} else {
				log.Printf("Indexed %s (%d/%d, %.1f%%)", name, snap.Completed, snap.Total, snap.Percent)
				searchers[name] = s
			}
			// Repo failures are reported separately and do not stop the build.
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, nil, err
	}

	b.markReady()

	if err := refs.removeUnclaimed(); err != nil {
		return nil, nil, err
	}
	if err := vcsDirs.removeUnclaimed(); err != nil {
		return nil, nil, poop.Chain(err)
	}

	// after all the repos are in good shape, we start their polling
	for _, s := range searchers {
		s.begin()
	}

	return searchers, errs, nil
}

// Creates a new Searcher that is available for searches as soon as this returns.
// This will pull or clone the target repo and start watching the repo for changes.
func New(dbpath, name string, repo *config.Repo) (*Searcher, error) {
	s, err := newSearcher(dbpath, name, repo, prepareCache(dbpath, repo), &foundRefs{}, makeLimiter(1))
	if err != nil {
		return nil, poop.Chain(err)
	}

	s.begin()

	return s, nil
}

// Update the vcs and reindex the given repo.
func updateAndReindex(
	s *Searcher,
	dbpath, name, rev string,
	cache repoCache,
	lim limiter) (string, bool) {

	// acquire a token from the rate limiter
	lim.Acquire()
	defer lim.Release()

	defer cache.lock()()
	repo := s.Repo
	newRev, err := cache.wd.PullOrClone(cache.dir, repo.Url)

	if err != nil {
		log.Printf("vcs pull error (%s - %s): %s", name, repo.Url, err)
		return rev, false
	}

	if newRev == rev {
		return rev, false
	}

	log.Printf("Rebuilding %s for %s", name, newRev)
	idx, err := buildRepoIndex(dbpath, name, repo, cache, newRev)
	if err != nil {
		log.Printf("failed index build (%s): %s", name, err)
		return rev, false
	}

	if err := s.swapIndexes(idx); err != nil {
		log.Printf("failed index swap (%s): %s", name, err)
		if err := idx.Destroy(); err != nil {
			log.Printf("failed to destroy index (%s): %s\n", name, err)
		}
		return rev, false
	}

	return newRev, true
}

func buildRepoIndex(dbpath, name string, repo *config.Repo, cache repoCache, rev string) (*index.Index, error) {
	timer := prometheus.NewTimer(indexBuildDuration.WithLabelValues(name))
	defer timer.ObserveDuration()

	autoFiles := repo.AutoGeneratedFiles
	if len(autoFiles) == 0 {
		var err error
		autoFiles, err = cache.wd.AutoGeneratedFiles(cache.dir, rev)
		if err != nil {
			// Attribute detection has historically been best-effort.
			log.Printf("Could not determine generated files for %s at %s: %v", cache.dir, rev, err)
		}
	}
	opt := &index.IndexOptions{
		ExcludeDotFiles:    repo.ExcludeDotFiles,
		SpecialFiles:       cache.wd.SpecialFiles(),
		AutoGeneratedFiles: autoFiles,
		Include:            repo.Include,
		Exclude:            repo.Exclude,
	}
	idxDir := nextIndexDir(dbpath)
	if err := os.Mkdir(idxDir, 0o755); err != nil {
		return nil, poop.Chain(err)
	}
	ref, err := index.Build(opt, idxDir, cache.wd.Walk(cache.dir, rev), repo.Url, rev)
	if err != nil {
		if cleanupErr := os.RemoveAll(idxDir); cleanupErr != nil {
			log.Printf("Failed to remove partial index %s: %v", idxDir, cleanupErr)
		}
		return nil, poop.Chain(err)
	}
	idx, err := ref.Open()
	if err != nil {
		return nil, poop.Chain(err)
	}
	indexBuildFilesIndexed.WithLabelValues(name).Observe(float64(idx.NumFiles()))
	return idx, nil
}

func openRepoIndex(dbpath, name string, repo *config.Repo, cache repoCache, refs *foundRefs) (*index.Index, error) {
	rev, err := cache.wd.PullOrClone(cache.dir, repo.Url)
	if err != nil {
		return nil, poop.Chain(err)
	}
	if ref := refs.claim(repo, rev); ref != nil {
		idx, err := ref.Open()
		return idx, poop.Chain(err)
	}
	return buildRepoIndex(dbpath, name, repo, cache, rev)
}

func newSearcher(
	dbpath, name string,
	repo *config.Repo,
	cache repoCache,
	refs *foundRefs,
	lim limiter) (*Searcher, error) {
	log.Printf("Searcher started for %s", name)
	if cache.err != nil {
		return nil, poop.Chain(cache.err)
	}
	defer cache.lock()()

	idx, err := openRepoIndex(dbpath, name, repo, cache, refs)
	if err != nil {
		return nil, poop.Chain(err)
	}
	rev := idx.Ref.Rev

	s := &Searcher{
		repoName:   name,
		idx:        idx,
		updateCh:   make(chan time.Time, 1),
		Repo:       repo,
		doneCh:     make(chan empty),
		shutdownCh: make(chan empty, 1),
	}

	go func() {

		// each searcher's poller is held until begin is called.
		<-s.updateCh

		// if all forms of updating are turned off, we're done here.
		if !repo.PollUpdatesEnabled() && !repo.PushUpdatesEnabled() {
			s.completeShutdown()
			return
		}

		var delay time.Duration
		if repo.PollUpdatesEnabled() {
			delay = time.Duration(repo.MsBetweenPolls) * time.Millisecond
		}

		for {
			// Wait for a signal to proceed
			s.waitForUpdate(delay)

			if s.shutdownRequested.Load() {
				s.completeShutdown()
				return
			}

			// attempt to update and reindex this searcher
			newRev, ok := updateAndReindex(s, dbpath, name, rev, cache, lim)
			if !ok {
				continue
			}

			rev = newRev

			// This is just a good time to GC since we know there will be a
			// whole set of dead posting lists on the heap. Ensuring these
			// go away quickly helps to prevent the heap from expanding
			// uncessarily.
			runtime.GC()

			reportOnMemory()
		}
	}()

	return s, nil
}
