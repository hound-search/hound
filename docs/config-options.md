- [ConfigOptions](#configoptions)
  * [MCP options](#mcp-options)
  * [Metrics options](#metrics-options)
  * [Git options](#git-options)
  * [SVN options](#svn-options)
  * [URL options](#url-options)
  * [Misc options](#misc-options)



# Config Options
Most of Hound's behavior is defined by a single `config.json` configuration file. A list of its available options are provided below, along with their defaults.

At startup, Hound logs warnings for unknown fields in the config, repository options, URL patterns, MCP options, and metrics options. Each warning includes the config filename and a JSON Pointer identifying the ignored field. These warnings do not prevent startup. Global and repository `vcs-config` settings are checked against the selected VCS driver (Git by default). Unknown VCS names produce a warning and their settings are left unchecked. Warnings refer to the original fields before global settings are merged into repositories. Invalid JSON, incompatible value types, and other existing configuration errors still prevent loading.

keys used in the config json file are the options,description provides details about keys.Default values gives idea about value which can be used for the option.


ConfigOption | Description | Default Values
:------ | :----- | :-----
max-concurrent-indexers | defines the total number of indexers required to be used for indexing code | 2
health-check-uri |  health check url for hound | `/healthz`
metrics | configure the Prometheus scrape endpoint; see [Metrics options](#metrics-options) | `null` (disabled)
dbpath | Directory where Hound stores repository checkouts and search indexes. Relative paths are resolved from the directory containing the config file. | `db`
title | Title used for the application | Hound
url-pattern | composed of base url and anchor values in form of key value pairs | n/a
vcs-config | holds the version control config, default VCS used in Hound is git.Other options for VCS are svn,mercurial,bitbucket,hg, etc.Refer to `config-example.json` to get the list of vcs and usage. Below tables provide detailed options list of each type of vcs | git
mcp | configure a [Model Context Protocol](https://modelcontextprotocol.io) endpoint for AI agents; see [MCP options](#mcp-options) (unauthenticated; keep it on localhost or behind a proxy) | `null` (disabled)
repos | holds the list of repos which are required to be indexed by Hound . Each Repo is added with reponame as a Json Key with options associated with repo as values similar to example provided in `config-example.json` | n/a

## MCP Options

Set `"mcp": true` in `config.json` to enable MCP at `/mcp`, or `"mcp": false` to disable it.
To customize the endpoint, set `mcp` to an object:

```json
"mcp": {
  "enabled": true,
  "path": "/mcp"
}
```

Omitting `mcp` or setting it to `null` disables MCP. An empty object (`"mcp": {}`) enables it with the defaults below.
Replace the old `"enable-mcp": true` option with `"mcp": true` or an `mcp` object.

Option | Description | Default
:------ | :----- | :-----
enabled | enable the MCP endpoint; set to `false` to disable it | `true`
path | absolute URL path for the endpoint, such as `/mcp` or `/api/mcp`; must not include a query string or fragment. Use the same path in your MCP client's URL. | `/mcp`

## Metrics Options

Set `"metrics": true` in `config.json` to enable Prometheus metrics at `/metrics`.
Omitting `metrics` or setting it to `null` or `false` disables the endpoint.
An empty object (`"metrics": {}`) enables it with the defaults below. To use a custom path:

```json
"metrics": {
  "path": "/monitoring/metrics"
}
```

Option | Description | Default
:------ | :----- | :-----
enabled | enable the metrics endpoint; set to `false` to disable it | `true`
path | absolute URL path for the metrics endpoint; must not include a query string or fragment | `/metrics`

## Git Options
List of options associated with git vcs in repos

GitOptions  | Description | Default Values
:------ | :----- | :-----
ms-between-poll | time interval to poll the repo url | 30s
detect-ref | use the remote's default branch | `false`
ref | use an explicit Git ref, overriding `detect-ref` | `master` when present, otherwise the remote's default branch

Hound stores Git repositories in a shallow bare cache and indexes committed files without checking them out. Checkout filters do not run: for example, Git LFS files are indexed as committed pointers. On upgrade, Hound clones into a new cache and reaps the old checkout during startup. A saved search index can still be reused if it matches the fetched revision. If fetching fails, Hound reports a startup error for that repository; the next start retries with the new cache layout.

## SVN Options

List of options available for SVN vcs in repos

SvnOptions  | Descriptions| Default Values
:------ | :-----| :-----
username  | user name for the svn repo | n/a
password | password to authenticate use for svn repo | n/a


## URL Options 
Options for url used for repo link under repos

URLOptions | Description | Default Values
:------ | :--- | :-----
display-name | alternative display name for repo | ""
url-pattern | when provided used by Hound for config|`{url}/blob/{rev}/{path}{anchor}`
anchor | when provided used for vcs config| `#L{line}`

## Misc Options
These options are available for repos

Options | Description | Default Values
:------ | :--- | :-----
exclude-dot-files | excludes filenames that start with dot|`true`
auto-generated-files | marks filenames as autogenerated in UI| `[]` (for git, Hound checks for git attributes with the `linguist-generated` attribute)
include | only indexes files whose path matches at least one of these regular expressions | `[]` (all files)
exclude | does not index files whose path matches any of these regular expressions, even if they match `include` | `[]`

`include` and `exclude` use [Go regular expression syntax](https://pkg.go.dev/regexp/syntax). They are matched against the path relative to the root of the repo, with `/` as the separator, and can match any part of it: `tests` also matches `src/contests.go`, while `^tests/` matches only files in the top-level `tests` directory. Skipped files are listed on the excluded files page. An invalid expression, such as the glob `*.java`, prevents the config from loading. Changing the patterns rebuilds the index of that repo at the next start.
