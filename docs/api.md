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

The endpoint returns the default Prometheus Go metrics and three search
histograms. All three cover the legacy HTTP and Hound RPC search APIs;
the per-repository duration also covers MCP searches:

| Metric | What it measures | Labels |
| --- | --- | --- |
| `hound_search_all_duration_seconds` | Wall-clock time spent searching all selected repositories for one request, excluding HTTP and response processing. | None |
| `hound_search_repo_duration_seconds` | Time spent searching one repository index. | `repository` |
| `hound_search_repo_files_opened` | Number of files opened during one successful search of a repository index. | `repository` |

The `repository` label uses names from the Hound configuration, not repository
URLs, search terms, or filenames. Each searched repository adds a set of
histogram series, so setups with many repositories will export more series.

To get searches per second over the past five minutes:

```promql
rate(hound_search_all_duration_seconds_count[5m])
```
