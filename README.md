# Hound

[![Go](https://github.com/hound-search/hound/actions/workflows/go.yaml/badge.svg?branch=main&event=push)](https://github.com/hound-search/hound/actions/workflows/go.yaml)

Hound is an extremely fast source code search engine. The core is based on this article (and code) from Russ Cox:
[Regular Expression Matching with a Trigram Index](http://swtch.com/~rsc/regexp/regexp4.html). Hound itself is a static
[React](http://facebook.github.io/react/) frontend that talks to a [Go](http://golang.org/) backend. The backend keeps an up-to-date index for each repository and answers searches through a minimal API. Here it is in action:

![Hound Screen Capture](imgs/screen_capture.gif)

## Quick Start Guide

### Building hound

0. Install [Go](https://go.dev/) 1.26 or 1.27 and [npm](https://github.com/npm/cli/#installation)

1. Clone the repository and run make.

```
git clone https://github.com/hound-search/hound.git
cd hound
make
```

The resulting binaries (`hound`, `houndd`) can be found in the `bin/` directory.

2. Create a config.json file and use it to list your repositories. Check out our [example-config.json](config-example.json)
   to see how to set up various types of repositories. For example, we can configure Hound to search its own source code using
   the config found in [default-config.json](default-config.json):

```json
{
    "dbpath": "db",
    "repos": {
        "Hound": {
            "url": "https://github.com/hound-search/hound.git",
            "vcs-config": {
                "ref": "main"
            }
        }
    }
}
```

A complete list of available config options can be found [here](docs/config-options.md).

3. Run the Hound server with `houndd` in the same directory as your `config.json`. You should see output similar to:

```
time=... level=INFO msg="Searcher started for statsd"
time=... level=INFO msg="Searcher started for Hound"
time=... level=INFO msg="All indexes built"
time=... level=INFO msg="Running server" url=http://localhost:6080
```

4. By default, hound hosts a web ui at http://localhost:6080 . Open it in your browser, and start searching.

`houndd` writes text logs to stderr by default. Text logs are colorized only
when the selected log stream is a terminal. Logging can be configured with:

| Flag | Default | Values |
| --- | --- | --- |
| `--log.level` | `info` | `debug`, `info`, `warn`, `error` |
| `--log.format` | `text` | `text`, `json` |
| `--log.to` | `stderr` | `stdout`, `stderr` |

For example, `houndd --log.format=json --log.to=stdout --log.level=warn` emits
warnings and errors as JSON to stdout. Existing standard-library `log` calls
are routed through the same handler at info level. Development subprocess
output continues to use its own stdout and stderr streams.

### Using Docker (1.14+)

0. [Install docker](https://docs.docker.com/get-docker/) if you don't have it. We need at least `Docker >= 1.14`.

1. Create a config.json file and use it to list your repositories. Check out our [example-config.json](config-example.json)
   to see how to set up various types of repositories. For example, we can configure Hound to search its own source code using
   the config found in [default-config.json](default-config.json).

#### Run with image from github

```
docker run -d -p 6080:6080 --name hound -v $(pwd):/data ghcr.io/hound-search/hound:latest
```

You should be able to navigate to [http://localhost:6080/](http://localhost:6080/) as usual.

#### Build image and container yourself

0. Clone repository

```
git clone https://github.com/hound-search/hound.git
cd hound
```

1. Build the image

```
docker build . --tag=hound
```

2. Create the container

```
docker create -p 6080:6080 --name hound -v $(pwd):/data hound
```

3. Starting and stopping the container

```
docker start hound
docker stop hound
```

## Running in Production

There are no special flags to run Hound in production. You can use the `--addr=:6880` flag to control the port to which the server binds.
Currently, Hound does not support TLS as most users simply run Hound behind either Apache or nginx. However, we are open to contributions to add TLS support.

## Using Hound from an AI agent (MCP)

Set `"mcp": true` in `config.json` to make `houndd` serve a [Model Context Protocol](https://modelcontextprotocol.io)
endpoint at `/mcp` (streamable HTTP). To customize the endpoint, use an object:

```json
"mcp": {
  "enabled": true,
  "path": "/mcp"
}
```

MCP is disabled when `mcp` is omitted, `null`, or `false`. An empty object (`"mcp": {}`) enables it at `/mcp`;
`enabled` defaults to `true` and `path` defaults to `/mcp`. Set `enabled` to `false` to disable it.
The path must be an absolute URL path, such as `/api/mcp`, without a query string or fragment.
Replace the old `"enable-mcp": true` option with `"mcp": true` or an `mcp` object. If you customize `path`, use that path in your agent's URL below.

Like the rest of Hound it has no authentication, so keep it on localhost or behind
your proxy. It exposes five tools: `search` (regex search with context, filtered by repos and paths), `list_repos`,
`list_files`, `read_file` and `reindex`. Every tool returns structured content with a declared output schema.

Register it with your agent, for example in Claude Code:

```
claude mcp add --transport http hound http://localhost:6080/mcp
```

or in any client that takes a JSON MCP config:

```json
{ "mcpServers": { "hound": { "type": "http", "url": "http://localhost:6080/mcp" } } }
```

## Why Another Code Search Tool?

We've used many similar tools in the past, and most of them are either too slow, too hard to configure, or require too much software to be installed.
Which brings us to...

## Requirements

-   Go 1.16+

Yup, that's it. You can proxy requests to the Go service through Apache/nginx/etc., but that's not required.

## Support

Currently Hound is only tested on MacOS and CentOS, but it should work on any \*nix system. Hound on Windows is not supported but we've heard it compiles and runs just fine (although it helps to exclude your data folder from Windows Search Indexer).

Hound supports the following version control systems:

-   Git - This is the default
-   Mercurial - use `"vcs" : "hg"` in the config
-   SVN - use `"vcs" : "svn"` in the config
-   Bazaar - use `"vcs" : "bzr"` in the config
-   Local - use `"vcs" : "local"` in the config

See [config-example.json](config-example.json) for examples of how to use each VCS.

## Private Repositories

There are a couple of ways to get Hound to index private repositories:

-   Use the `local` pseudo-vcs driver. This allows you to index a local directory. You can set `"watch-changes" : true` to calculate a recursive hash of all the files in the directory and automatically re-index.
-   Use the `file://` protocol. This allows you to index a local clone of a repository. The downside here is that the polling to keep the repo up to date will
    not work. (This also doesn't work on local folders that are not of a supported repository type.) If you're using Docker, you must mount a volume to your repository (e.g., `-v $(pwd)/src:/src`) and use the relative path to the repo in your configuration.
-   Use SSH style URLs in the config: `"url" : "git@github.com:foo/bar.git"`. As long as you have your
    [SSH keys](https://help.github.com/articles/generating-ssh-keys/) set up on the box where Hound is running this will work.

## Keeping Repos Updated

By default Hound polls the URL in the config for updates every 30 seconds. You can override this value by setting the `ms-between-poll` key on a per repo basis in the config. If you are indexing a large number of repositories, you may also be interested in tweaking the `max-concurrent-indexers` property. You can see how these work in the [example config](config-example.json).

## Checking Indexing Progress

With many repositories the initial index build can take a while. Hound logs one line per repository as it finishes, including how many repositories are done overall:

```
2026/01/01 09:00:00 Building indexes for 1300 repositories...
2026/01/01 09:00:05 Indexed some-repo (1/1300, 0.1%)
...
2026/01/01 09:10:00 Failed to index other-repo (512/1300, 39.4%): ...
```

The same progress is available over HTTP while indexes are still building (the search UI and search APIs return `503` until then):

```
$ curl http://localhost:6080/api/v1/status
{"ready":false,"total":1300,"indexed":511,"failed":1,"completed":512,"remaining":788,"percent":39.4,"in-progress":["some-repo"],"elapsed-ms":600000,"eta-seconds":923}
```

`ready` flips to `true` once every repository has either been indexed or failed, which is also when Hound starts answering searches. `eta-seconds` is a rough estimate of the remaining time at the current completion rate and is omitted until the first repository finishes. Counting `idx-*`/`vcs-*` directories under the data path is not a reliable progress measure: there is one of each per repository, plus leftovers from previous runs.

## Filtering by Subgroup

Name repos after their GitLab path (for example, `project/subproject/repo2`) to search a whole subgroup with a wildcard in the `repos` parameter:

```
/?q=my-query&repos=project/subproject/*
```

This searches every repo under `project/subproject/`, including nested subgroups, but excludes repos such as `project/repo1`. Wildcards can appear anywhere in the filter and can be mixed with exact names using commas. `repos=*` still means all repos. Filters can also be written against repo URLs, for example `repos=https://gitlab.com/project/subproject/*`.

## Editor Integration

Currently the following editors have plugins that support Hound:

-   [Sublime Text](https://github.com/bgreenlee/SublimeHound)
-   [Vim](https://github.com/urthbound/hound.vim)
-   [Emacs](https://github.com/ryoung786/hound.el)
-   [Visual Studio Code](https://github.com/sjzext/vscode-hound)

## Hacking on Hound

### Editing & Building

#### Requirements:

-   make
-   [Node.js 26](https://nodejs.org/en/download) with npm

```
git clone https://github.com/hound-search/hound.git
cd hound
make
```

The hound executables will be available in `bin`.

### Testing

There are an increasing number of tests in each of the packages in Hound. Please make sure these pass before uploading your Pull Request. You can run the tests with the following command.
To run the entire test suite, use:

```
make test
```

If you want to just run the JavaScript test suite, use:

```
npm test
```

Any Go files that end in `_test.go` are assumed to be test files. Similarly, any JavaScript files that ends in `.test.js` are automatically run by Jest, our test runner. Tests should live next to the files that they cover.
[Check out Jest's docs](https://jestjs.io/docs/en/getting-started) for more details on writing Jest tests,
and [check out Go's testing docs](https://golang.org/pkg/testing/) for more details on testing Go code.

### Working on the web UI

Hound includes a web UI that is composed of several files (html, css, javascript, etc.).
To compile UI changes use:

```
make ui
```

To make development easier, there is a flag that will read the files from the file system (allowing the much-loved edit/refresh cycle).

First you should ensure you have all the dependencies installed that you need by running:

```
make dev
```

Then run the hound server with the --dev option:

```
bin/houndd --dev
```

## Get in Touch

Created at [Etsy](https://www.etsy.com) by:

-   [Kelly Norton](https://github.com/kellegous)
-   [Jonathan Klein](https://github.com/jklein)

Hound is maintained by:

-   [Kelly Norton](https://github.com/kellegous)

## Thank You

Thank you to OpenAI for supporting Hound and other open source projects through the [Codex for Open Source program](https://developers.openai.com/community/codex-for-oss).

### Former Maintainers

Thank you to the former maintainers who helped build and maintain Hound.

-   [David Schott](https://github.com/dschott68)
-   [Jacob Rose](https://github.com/jacobrose)
-   [Nick Sawyer](https://github.com/nickmoorman)
-   [Salem Hilal](https://github.com/salemhilal)
-   [Brad Greenlee](https://github.com/bgreenlee)
-   [Jeffery Swensen](https://github.com/jeffswensen)
-   [Ifeanyi Agu](https://github.com/twizzyyanki)
-   [Joe Torraca](https://github.com/jvt)
-   [Gabe Aguilar](https://github.com/gmcaguilar)
-   [Greg Petroski](https://github.com/gpetroski)
