API
---

## `/` serves the web app

## `/api/v1/repos` returns list of indexed repositories

## `/api/v1/search` performs searches

For example using cURL to search for `foobar` in Hound:

```console
curl 'https://hound.example.com/api/v1/search?repos=Hound&q=foobar'
```

## `/api/v1/excludes` returns list of excluded files

## `/api/v1/update` and `/api/v1/github-webhook` hook for updating repositories

## `/healthz` health-check

As configured by `health-check-uri` in the configuration. Defaults to `/healthz`.

## `/metrics` Prometheus metrics

Set `"metrics": true` in `config.json` to enable the endpoint at `/metrics`,
or set `"metrics": {"path": "/monitoring/metrics"}` to use a custom path. The
endpoint is available while indexes are building and is disabled by default.
See [Metrics options](config-options.md#metrics-options).

The endpoint returns the default Prometheus Go metrics and Hound's
per-repository search and index build histograms. The search histograms cover
legacy HTTP, RPC, and MCP searches:

| Metric | What it measures | Labels |
| --- | --- | --- |
| `hound_search_repo_duration_seconds` | Time spent searching one repository index. | `repository` |
| `hound_search_repo_files_opened` | Number of files opened during one successful search of a repository index. | `repository` |
| `hound_search_index_build_duration_seconds` | Time spent attempting to build one repository index, including failed attempts. | `repository` |
| `hound_search_index_build_files_indexed` | Number of searchable files in one successfully built index, excluding skipped files. | `repository` |

Build observations cover fresh indexes at startup and later rebuilds. They
exclude VCS fetching and reuse of an existing index.

The `repository` label uses names from the Hound configuration, not repository
URLs, search terms, or filenames. Each repository with search or build
observations adds histogram series, so setups with many repositories will
export more series.

To get searches per second by repository over the past five minutes:

```promql
sum by (repository) (rate(hound_search_repo_duration_seconds_count[5m]))
```
