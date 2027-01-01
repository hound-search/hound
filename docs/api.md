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

It returns the default Prometheus Go metrics plus search duration across all
selected repositories, per-repository search duration, and files opened per
repository. These search metrics cover both the legacy HTTP API and the
Hound RPC API.

To get the number of searches as a five-minute running average:

```
rate(hound_api_search_all_duration_seconds_count[5m])
```
