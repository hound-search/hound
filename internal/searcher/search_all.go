package searcher

import (
	"context"
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"golang.org/x/sync/errgroup"

	"github.com/hound-search/hound/internal/index"
)

var (
	searchRequestDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name: "hound_search_all_duration_seconds",
		Help: "Time spent searching all selected repositories for one search request in seconds.",
	})
	searchIndexDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "hound_search_repo_duration_seconds",
		Help: "Time spent searching one repository index in seconds.",
	}, []string{"repository"})
	searchIndexFilesOpened = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "hound_search_repo_files_opened",
		Help:    "Number of files opened during one successful search of a repository index.",
		Buckets: prometheus.ExponentialBuckets(1, 2, 10),
	}, []string{"repository"})
)

type RepoSearchResult struct {
	Repo     string
	Response *index.SearchResponse
}

type RepoSearchError struct {
	Repo string
	Err  error
}

func (e *RepoSearchError) Error() string {
	return fmt.Sprintf("repo %q: %v", e.Repo, e.Err)
}

func (e *RepoSearchError) Unwrap() error {
	return e.Err
}

// SearchAll searches the selected repositories in parallel.
func SearchAll(
	ctx context.Context,
	query string,
	opts *index.SearchOptions,
	repos []string,
	idx map[string]*Searcher,
) ([]RepoSearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	timer := prometheus.NewTimer(searchRequestDuration)
	defer timer.ObserveDuration()

	responses := make([]RepoSearchResult, len(repos))
	{
		g, ctx := errgroup.WithContext(ctx)
		for i, repo := range repos {
			g.Go(func() error {
				timer := prometheus.NewTimer(searchIndexDuration.WithLabelValues(repo))
				res, err := idx[repo].SearchContext(ctx, query, opts)
				timer.ObserveDuration()
				if err != nil {
					return &RepoSearchError{Repo: repo, Err: err}
				}
				searchIndexFilesOpened.WithLabelValues(repo).Observe(float64(res.FilesOpened))
				responses[i] = RepoSearchResult{Repo: repo, Response: res}
				return nil
			})
		}

		if err := g.Wait(); err != nil {
			return nil, err
		}
	}
	return responses, nil
}
