package searcher

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"

	"github.com/hound-search/hound/internal/index"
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

	responses := make([]RepoSearchResult, len(repos))
	{
		g, ctx := errgroup.WithContext(ctx)
		for i, repo := range repos {
			g.Go(func() error {
				res, err := idx[repo].SearchContext(ctx, query, opts)
				if err != nil {
					return &RepoSearchError{Repo: repo, Err: err}
				}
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
