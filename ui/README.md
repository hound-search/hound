# Hound UI

From the repository root, build and run the embedded v2 UI with:

```sh
make && bin/houndd --uiv2
```

For Vite development, run `bin/houndd --uiv2-dev=ui:5173` from the repository
root after building. Hound starts Vite and proxies its assets; open the Hound
origin (by default `http://localhost:6080`), not the Vite port, for the same-origin
RPCs and OpenSearch document. Without either v2 flag, Hound still serves the legacy UI.

Both v2 modes serve search at `/` and the exclusions page at
`/excluded_files.html`. Search submissions write shareable query parameters.
The exclusions link and **Home** are ordinary links; use browser Back to return
to the previous search URL, or use **Home** to start a fresh search. Both pages
advertise OpenSearch at `/open_search.xml`.

Run `make` before using npm commands in this directory. It installs dependencies,
generates protobuf types, and builds the UI; standalone `npm run build` without
first running `make` is not supported. Run `npm run lint` for lint checks.

Run `npm test` in this directory for a single Vitest run, or `npm test -- --watch`
while developing. Tests use jsdom and React Testing Library. `make test` from the
repository root runs the Go tests, legacy UI tests, and these UI tests.

## RPC client

After changing `../hound.proto`, run `npm run generate` from this directory
to regenerate `src/gen/hound_pb.ts` (ignored by Git). Generation uses the repository's
Go-managed Buf tool and the pinned local Protobuf-ES generator. Go must be
installed. The separate `buf.gen.yaml` leaves backend generation independent
of the npm toolchain.

Use the browser client factory to call any Hound RPC:

```ts
import { createClient } from "./client";

const client = createClient();
const { title, repos } = await client.getConfig({});
const response = await client.search({ query: "example", includeStats: true });
```

The default base URL is the current browser origin, where Hound serves
`/hound.HoundService/*`. Pass an explicit backend origin to
`createClient(baseUrl)` when needed; a separate development origin requires
a proxy or backend CORS support. Generated message schemas, types, and the
`HoundService` descriptor are exported from `src/gen/hound_pb.ts`.

The app wraps its component tree in `ClientProvider`. Components and hooks
can call `useClient()` from `src/useClient.ts` to access the shared,
typed client. Calling the hook outside the provider throws a descriptive error.

For tests or an alternate backend, pass a stable `Client` through the
provider's `client` prop. The provider uses the injected client directly; otherwise
it creates and memoizes a client for the current browser origin. No RPC is sent
until a consumer calls a client method.

## Configuration

`ConfigProvider` sits inside `ClientProvider` and fetches `GetConfig`
on mount. It renders children while loading so they can show their own loading
and error states. Configuration comes entirely from RPC.

```ts
import { useConfig } from "./useConfig";
import { useRepos } from "./useRepos";

const { config, isLoading, error, refresh } = useConfig();
const { repos, getRepo, getDisplayName } = useRepos();
```

`config` is undefined until the first successful response. Call `refresh()` to
refresh or retry; it clears the error and retains any successful configuration
while fetching. Errors are typed Connect errors. An empty repository list is a
successful response, so use `isLoading` and `error` to distinguish those states.

`useRepos()` shares the same loading, error, and refresh state. `getRepo(name)`
returns the repository or undefined; `getDisplayName(name)` prefers the configured
label, then a name derived from the remote URL, then the repository identifier.
All consumers share the provider's request.

The provider synchronizes `document.title` after successful responses and restores
the previous title on unmount. Superseded requests are aborted and their results
ignored. Replacing the RPC client discards the previous server's configuration
and starts a fresh request. Both hooks require `ConfigProvider`.

## Search

`SearchProvider` shares submitted searches across its subtree. It requires
`ClientProvider` and sends no requests until `search()` is called.

```ts
import { useSearchState, useSearchActions } from "./useSearch";

const { status, results, stats, elapsedMs, error, pagination } = useSearchState();
const { search, loadMore, cancel, clear } = useSearchActions();

await search({ query: "example", repos: ["hound"], ignoreCase: true });
const page = pagination.get("hound");
if (page?.hasMore && !page.isLoading) await loadMore("hound");
```

`useSearch()` combines both hooks. Action-only consumers do not subscribe to
state changes. Form drafts and URL synchronization belong in consuming components.

Search status is `idle`, `loading`, `success`, `error`, or `canceled`. New searches
clear prior results and pagination. An empty query clears state without an RPC;
whitespace remains a valid query. Search options use the generated RPC field names,
with a default of 20 files per repository and statistics enabled. Explicit zero,
false, and optional server defaults are preserved. Initial offset is always zero.
The submitted request is available as `request` in the state.

`stats` contains the initial response's server statistics (including protobuf bigint
and duration types); `elapsedMs` measures the initial RPC's elapsed client time.
Pagination does not replace or accumulate those statistics.

`loadMore(repo)` uses the submitted options and number of loaded files as the
offset, appending only that repository's files. Different repositories can load
concurrently; duplicate pending requests and exhausted/unknown repositories are
ignored. Each `pagination` entry exposes `isLoading`, `error`, and `hasMore`.
Page failures retain matches and can be retried with `loadMore(repo)`. Empty pages
stop pagination. A changed revision produces a page error requiring a new search,
so matches from different revisions are never combined. Result counts reflect the
server's matching-line cap and may not include every matching file in a repository.

Search and page failures are typed Connect errors in state; action promises resolve
after handling errors or cancellation. `cancel()` aborts pending work and retains
loaded results, allowing canceled pages to be retried. `clear()` also removes all
submitted state. New searches, unmounting, and client replacement abort pending
requests; late responses are ignored. Client replacement starts with idle state.

## Repository exclusions

```ts
import { useRepoExclusions } from "./useRepoExclusions";

const { exclusions, isLoading, error, refresh } = useRepoExclusions(selectedRepo);
```

The hook requires `HoundClientProvider` and fetches `GetExclusions` when a nonempty
repository name is supplied. Pass undefined, null, or an empty string while the
exclusions view is closed or no repository is selected; no RPC is sent and
`refresh()` does nothing. Each hook instance manages its own request.

`exclusions` is always an array, empty before loading or when there are no
excluded files. Use `isLoading` and `error` to display request status. `error` is a typed Connect error. `refresh()` refreshes or retries,
clearing errors while retaining any successfully loaded exclusions for that repo.
Normal rerenders do not refetch. Changing repositories or RPC clients discards
previous data and errors and starts a fresh request. Disabling the hook or
unmounting aborts pending work, and superseded responses are ignored.

## Repository updates

```ts
import { useRepoUpdate } from "./useRepoUpdate";

const { update, isPending, error, updated } = useRepoUpdate();
await update(["hound"]);
// Call update() or update([]) explicitly to request all indexed repositories.
```

The hook requires `HoundClientProvider`. It sends no RPC on mount or rerender.
`update(repos)` snapshots and deduplicates repository names, clears previous results
and errors, and exposes `isPending` until the request settles. Each hook instance
allows one pending request; overlapping calls are ignored, including calls with
different repository lists. Disable the update control while `isPending` is true.

`updated` is undefined before success and contains the RPC's per-repository boolean
results afterward. True means the update request was accepted; false means it was
not accepted. Neither indicates completed indexing. An empty result map is still
a successful response. Search results, configuration, and exclusions are not
automatically refreshed.

Failures are typed Connect errors in `error`; the action promise resolves after
handling the failure. Retry explicitly by calling `update(repos)` again. There are
no automatic retries. Client replacement resets state; replacement and unmounting
abort the client request and ignore late responses. Aborting a request does not
undo an update the server may already have accepted.
