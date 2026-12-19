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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kellegous/poop"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/index"
)

type Searcher struct {
	idx  *index.Index
	lck  sync.RWMutex
	Repo *config.Repo

	// The channel is used to request updates from the API and
	// to signal that it is ok for searchers to begin polling.
	// It has a buffer size of 1 to allow at most one pending
	// update at a time.
	updateCh chan time.Time

	shutdownRequested atomic.Bool
	shutdownCh        chan empty
	doneCh            chan empty
}

// Struct used to send the results from newSearcherConcurrent function.
// This struct can either have a non-nil searcher or a non-nil error
// depending on what newSearcher function returns.
type searcherResult struct {
	name       string
	searcher   *Searcher
	err        error
	keepLegacy bool
}

type empty struct{}
type limiter chan bool

/**
 * Holds a set of IndexRefs that were found in the dbpath at startup,
 * these indexes can be 'claimed' and re-used by newly created searchers.
 */
type foundRefs struct {
	refs         []*index.IndexRef
	claimed      map[*index.IndexRef]bool
	retainedURLs map[string]bool
	lock         sync.Mutex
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

/**
 * Find an Index ref for the repo url and rev, returns nil if no such
 * ref exists.
 */
func (r *foundRefs) find(url, rev string) *index.IndexRef {
	r.lock.Lock()
	defer r.lock.Unlock()
	for _, ref := range r.refs {
		if !r.claimed[ref] && ref.Url == url && ref.Rev == rev {
			return ref
		}
	}
	return nil
}

/**
 * Claim a ref for reuse. This ensures they ref will not be garbage
 * collected at the end of startup.
 */
func (r *foundRefs) claim(ref *index.IndexRef) {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.claimed[ref] = true
}

func (r *foundRefs) retainURL(url string) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.retainedURLs == nil {
		r.retainedURLs = make(map[string]bool)
	}
	r.retainedURLs[url] = true
}

/**
 * Delete the directorires associated with all IndexRefs that were
 * found in the dbpath but were not claimed during startup.
 */
func (r *foundRefs) removeUnclaimed() error {
	r.lock.Lock()
	defer r.lock.Unlock()

	for _, ref := range r.refs {
		if r.claimed[ref] || r.retainedURLs[ref.Url] {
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
func (s *Searcher) SearchContext(ctx context.Context, pat string, opt *index.SearchOptions) (*index.SearchResponse, error) {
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

// Get the excluded files as a JSON string. This is only used for returning
// the data directly to clients (thus JSON).
func (s *Searcher) GetExcludedFiles() string {
	dat, err := s.ReadExcludedFiles()
	if err != nil {
		log.Printf("Couldn't read excluded_files.json %v\n", err)
	}
	return string(dat)
}

// ReadExcludedFiles reads the exclusions recorded for the active index.
func (s *Searcher) ReadExcludedFiles() ([]byte, error) {
	s.lck.RLock()
	defer s.lck.RUnlock()
	return os.ReadFile(filepath.Join(s.idx.GetDir(), "excluded_files.json"))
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
	h.Write([]byte(name)) //nolint
	return hex.EncodeToString(h.Sum(nil))
}

// reapUnusedVCS removes only paths matching the managed VCS cache naming scheme.
// RemoveAll removes a symlink itself, not its target (used by the local driver).
func reapUnusedVCS(dbpath string, claimed map[string]bool) error {
	entries, err := os.ReadDir(dbpath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return poop.Chain(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		digest, ok := strings.CutPrefix(name, "vcs-")
		if !ok || len(digest) != sha1.Size*2 || strings.Trim(digest, "0123456789abcdef") != "" || claimed[name] {
			continue
		}
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dbpath, name)); err != nil {
			return poop.Chain(err)
		}
	}
	return nil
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

	claimedVCS := make(map[string]bool, n)
	caches := make(map[string]repoCache, n)
	for name, repo := range cfg.Repos {
		cache := prepareCache(cfg.DbPath, repo)
		caches[name] = cache
		claimedVCS[filepath.Base(cache.dir)] = true
	}

	lim := makeLimiter(cfg.MaxConcurrentIndexers)

	// Channel to receive the results from newSearcherConcurrent function.
	resultCh := make(chan searcherResult, n)

	log.Printf("Building indexes for %d repositories...", n)

	// Start new searchers for all repos in different go routines while
	// respecting cfg.MaxConcurrentIndexers.
	for name, repo := range cfg.Repos {
		go newSearcherConcurrent(cfg.DbPath, name, repo, caches[name], refs, lim, b, resultCh)
	}

	// Collect the results on resultCh channel for all repos.
	for i := 0; i < n; i++ {
		r := <-resultCh
		if r.keepLegacy {
			claimedVCS[filepath.Base(caches[r.name].legacy)] = true
		}
		b.finish(r.name, r.err == nil)
		snap := b.Status()
		if r.err != nil {
			log.Printf("Failed to index %s (%d/%d, %.1f%%): %v", r.name, snap.Completed, snap.Total, snap.Percent, r.err)
			errs[r.name] = r.err
			continue
		}
		log.Printf("Indexed %s (%d/%d, %.1f%%)", r.name, snap.Completed, snap.Total, snap.Percent)
		searchers[r.name] = r.searcher
	}

	b.markReady()

	if err := refs.removeUnclaimed(); err != nil {
		return nil, nil, err
	}
	if err := reapUnusedVCS(cfg.DbPath, claimedVCS); err != nil {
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
	s, _, err := newSearcher(dbpath, name, repo, prepareCache(dbpath, repo), &foundRefs{}, makeLimiter(1))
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
	idx, err := buildRepoIndex(dbpath, repo, cache, newRev)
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

func buildRepoIndex(dbpath string, repo *config.Repo, cache repoCache, rev string) (*index.Index, error) {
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
	return idx, poop.Chain(err)
}

func openRepoIndex(dbpath string, repo *config.Repo, cache repoCache, refs *foundRefs) (*index.Index, error) {
	rev, err := cache.wd.PullOrClone(cache.dir, repo.Url)
	if err != nil {
		return nil, poop.Chain(err)
	}
	if ref := refs.find(repo.Url, rev); ref != nil {
		idx, err := ref.Open()
		if err == nil {
			refs.claim(ref)
		}
		return idx, poop.Chain(err)
	}
	return buildRepoIndex(dbpath, repo, cache, rev)
}

// Open a saved index only if it matches a cache revision. A URL can have
// several indexes, so the URL alone is not enough to select one. Try the
// legacy checkout first; the new cache may have fetched an unindexed commit.
func openSavedIndex(repo *config.Repo, cache repoCache, refs *foundRefs) (*index.Index, error) {
	for _, dir := range []string{cache.legacy, cache.dir} {
		rev, err := cache.wd.HeadRev(dir)
		if err != nil {
			continue
		}
		if ref := refs.find(repo.Url, rev); ref != nil {
			idx, err := ref.Open()
			if err == nil {
				refs.claim(ref)
				return idx, nil
			}
		}
	}
	return nil, poop.New("no saved index matches a cached revision")
}

// The second result reports whether startup should retain the legacy cache.
func newSearcher(
	dbpath, name string,
	repo *config.Repo,
	cache repoCache,
	refs *foundRefs,
	lim limiter) (*Searcher, bool, error) {
	log.Printf("Searcher started for %s", name)
	if cache.err != nil {
		if cache.legacy != "" {
			refs.retainURL(repo.Url)
		}
		return nil, cache.legacy != "", poop.Chain(cache.err)
	}
	defer cache.lock()()

	idx, err := openRepoIndex(dbpath, repo, cache, refs)
	keepLegacy := err != nil && cache.legacy != ""
	if keepLegacy {
		refs.retainURL(repo.Url)
		fallback, fallbackErr := openSavedIndex(repo, cache, refs)
		if fallbackErr == nil {
			log.Printf("VCS sync for %s failed; serving saved index: %v", name, err)
			idx, err = fallback, nil
		}
	}
	if err != nil {
		return nil, keepLegacy, poop.Chain(err)
	}
	rev := idx.Ref.Rev

	s := &Searcher{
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

	return s, keepLegacy, nil
}

// This function is a wrapper around `newSearcher` function.
// It respects the parameter `cfg.MaxConcurrentIndexers` while making the
// creation of searchers for various repositories concurrent.
func newSearcherConcurrent(
	dbpath, name string,
	repo *config.Repo,
	cache repoCache,
	refs *foundRefs,
	lim limiter,
	builder *Builder,
	resultCh chan searcherResult) {

	// acquire a token from the rate limiter
	lim.Acquire()
	defer lim.Release()

	builder.start(name)

	s, keepLegacy, err := newSearcher(dbpath, name, repo, cache, refs, lim)
	resultCh <- searcherResult{
		name:       name,
		searcher:   s,
		err:        err,
		keepLegacy: keepLegacy,
	}
}
