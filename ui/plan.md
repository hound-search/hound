# Modern Hound UI implementation plan

## Goal and scope

Replace the legacy UI with a maintainable React + TypeScript application built by Vite, with component-scoped CSS Modules. Preserve search and excluded-file functionality, shareable URLs, source links, and keyboard usability. This document is an implementation specification. The implementation status and handoff below records completed work; other recommendations remain proposed defaults.

Do not remove the legacy app or change the production UI default until the new app passes the acceptance checklist. Repository update controls, new search options, syntax highlighting, and a general-purpose design system are outside initial parity scope.

## Read before starting

- `internal/ui/assets/js/hound.js`: legacy search model, form, results, expansion, pagination, and history behavior.
- `internal/ui/assets/js/common.js` and `common.test.js`: repository URL construction, repository filter normalization, and Go-to-JavaScript regex handling.
- `internal/ui/assets/js/excluded_files.js`: excluded-files page.
- `internal/ui/assets/css/hound.css`: layout, code display, badges, and exclusions styling.
- `internal/ui/assets/index.tpl.html`, `excluded_files.tpl.html`, and `open_search.tpl.xml`: document metadata and legacy entry points.
- `ui/README.md`: supported development, generation, build, and test commands.
- `hound.proto`: authoritative RPC fields and semantics; generated types live in `ui/src/gen/hound_pb.ts`.
- `ui/src/searchStore.ts` and existing provider/hook tests: already implemented request lifecycle and pagination contracts.
- `internal/ui/assets.go`, backend routing, and `Makefile`: embedded assets and development integration.

Paths in this document are relative to the repository root unless shown in the proposed `src` tree.

## Existing foundation: reuse it

The app mounts `ClientProvider`, `ConfigProvider`, and `SearchProvider` under StrictMode. `App.tsx` selects `SearchPage` or `ExcludedFilesPage` within `AppShell`. The v2 preview works through Hound in both embedded and Vite modes; the unflagged production default is still legacy.

- `useClient`: injectable typed Connect client; default origin is the browser origin.
- `useConfig` / `useRepos`: shared configuration fetch, retry, title synchronization, repository lookup, and display names.
- `useSearchState` / `useSearchActions`: separate subscriptions and stable actions; `useSearch` combines them.
- `searchStore`: submitted request snapshots, new-search cancellation, stale-response protection, initial results, client elapsed time, server statistics, and independent per-repository pagination/retry. Defaults to 20 files per repository and includes statistics.
- `useRepoExclusions`: fetches only for a selected repository and cancels superseded requests.
- `useRepoUpdate`: already exists but has no legacy UI counterpart; do not expose it as part of this migration.

Do not introduce another request cache/store, fetch configuration separately in components, or edit generated protobuf code. Keep existing public hook contracts stable unless an integration requirement demonstrates a necessary change.

## Behavioral parity checklist

- Search regular expressions or literal text, optionally ignoring case.
- Include and exclude file-path regexes; select multiple repositories. Empty selection means all repositories.
- Trim form query/path fields only on explicit submission, matching legacy form behavior. URL restoration preserves decoded patterns verbatim, including whitespace-only queries. The store deliberately accepts whitespace; do not change its contract.
- Restore searches from query parameters and run a nonempty initial URL query once configuration is available. An explicit URL filter matching no configured repositories returns no results without an RPC; it must not broaden to all repositories.
- Update shareable URLs on explicit submission; restore form and submitted search on Back/Forward without adding another history entry.
- Show distinct idle, searching, no-results, and error states; handle configuration failure and an empty configured repository list.
- Group results by repository, file, and coalesced context block.
- Preserve whitespace, horizontal code scrolling, match highlighting, and revision-specific file/line links.
- Collapse generated files initially; support individual files, repository-wide file expansion/collapse, and expand/collapse all.
- Load additional matching files per repository, with pending state and local retry that retains existing results.
- Display client elapsed milliseconds, server elapsed milliseconds, and files opened.
- Provide excluded-file repository selection, filename links, reasons, loading, empty, error, and retry states.
- Preserve configured document title, favicon, and OpenSearch discovery/integration.

## Two existing behavioral differences

1. **Repository result ordering.** Legacy `Model.Search` sorts by descending number of returned files (`Matches.length`), then repository name. The RPC contract returns repositories ordered by name, and the new store preserves that order. Proposed parity behavior: derive the legacy initial ordering in a presentation helper, then retain that repository order when pages append; do not reorder groups under the user's cursor after loading more. Do not sort by matching-line count or `filesWithMatch`, which differ from the legacy comparator.
2. **Additional-results loading.** Legacy initially returns 20 files per repository, then its “Load all” action requests up to 2,000 additional files per click (all remaining when fewer remain). The new store defaults to another 20-file page using the submitted request's `fileLimit`. Proposed modern behavior: keep the store's bounded page loading and label the action “Load more files,” showing loaded/available file counts. Do not promise “all” or describe file counts as line-match counts. Counts may be limited by the server's matching-line cap.

Record any choice to override these defaults here before changing implementation or acceptance tests.

## Architecture and ownership

Use feature folders, colocated components/tests/styles, and pure domain helpers. Avoid a large `App.tsx`, generic utility dumping grounds, imperative child refs, and a component for every HTML element.

```text
ui/src/
  app/
    AppShell.tsx
    AppShell.module.css
  features/
    search/
      components/
      hooks/
        useSearchUrlState.ts
      searchParams.ts
      matchBlocks.ts
      highlighting.ts
      resultOrder.ts
      expansion.ts
    exclusions/
      ExcludedFilesPage.tsx
      ExcludedFilesTable.tsx
  shared/
    components/
    repositoryLinks.ts
    formatters.ts
  styles/
    tokens.css
    global.css
  gen/                         # generated, do not hand-edit
```

Existing providers and hooks can remain at their current paths during implementation to avoid unrelated churn. `App.tsx` remains the page composition entry point and `main.tsx` remains provider/bootstrap ownership.

### State boundaries

- **Form draft:** owned by `SearchForm`; controlled inputs. Editing does not change submitted results or pagination.
- **Submitted search:** existing search store; the `request` snapshot drives highlighting and additional-page requests.
- **URL:** `useSearchUrlState` plus pure codec helpers; handles initialization, explicit submission, and `popstate`. No component should independently listen to history or perform URL-triggered searches.
- **Expansion:** reducer owned by the results tree, keyed by repository + filename, reset on a new submitted search. Repository and global actions update descendant file states declaratively. Legacy repository toggles collapse/expand file bodies while leaving file headers visible; preserve this behavior rather than hiding the entire list.
- **Exclusions selection:** page-local repository name; passed to `useRepoExclusions`. Never pass a repository object in place of its name.

### Shared implementation contracts

Agree these exports before parallel implementation; use generated message types for RPC data and explicit UI types for derived data.

- `SearchDraft = { query: string; fileRegexp: string; excludeFileRegexp: string; ignoreCase: boolean; literalSearch: boolean; repos: string[] }`.
- `parseSearchParams(search: string): SearchDraft` and `serializeSearchParams(draft: SearchDraft): string`. Support `q`, `i`, `literal`, `files`, `excludeFiles`, `repos`; boolean values `fosho`, `true`, `1` (case insensitive) mean true; missing values mean false. Empty repositories and `*` mean all. Use `URLSearchParams` to handle encoding and classic `+` spaces.
- `normalizeSearchDraft(draft, validRepoNames): SearchDraft`: trim text for explicit form submission and normalize repository selection. `resolveSearchRepos(repos, validRepoNames): string[] | null` deduplicates/filters names and returns `[]` for all or `null` for an explicit filter with no valid names. Use it independently for URL restoration without trimming any patterns. Do not erase URL selections before configuration loads.
- `toSearchOptions(draft): SearchOptions`: map to generated RPC field names; pagination/statistics remain store defaults.
- `CodeLineData = { number: number; content: string; isMatch: boolean }`; `coalesceMatches(matches: readonly LineMatch[]): CodeLineData[][]` merges overlapping context and preserves matching-line flags.
- `HighlightSegment = { text: string; isMatch: boolean }`; compile the submitted query with literal/ignore-case behavior and segment matching lines. Preserve leading Go inline flags supported by legacy conversion; unsupported JavaScript patterns render plain text. Zero-length matches must terminate safely. Never use `dangerouslySetInnerHTML`.
- Repository helpers accept generated `Repo` plus filename, optional line, and revision. Preserve custom `baseUrl`/anchor template variables, SSH URL normalization, `.git` stripping, and GitHub wiki transformations. Missing metadata should render usable text rather than crashing or inventing links. Use the shared `repositoryDisplayName` fallback (configured name, derived owner/repository, repository identifier), also used by `useRepos().getDisplayName`.
- Formatting helpers handle protobuf `Duration` and bigint counts without lossy bitwise conversion. Server time converts seconds/nanoseconds to milliseconds; client time uses `elapsedMs` from the store.
- `SearchForm` accepts initial/restored draft and `onSubmit(draft)`; a URL restoration replaces the draft, ordinary result updates do not.
- Results components receive generated result objects, submitted request, repository metadata, expansion controls, and per-repository pagination state/actions. Presentational children do not call RPC directly.

## Component inventory

| Component | Responsibility and dependencies |
| --- | --- |
| `App` / `AppShell` — complete | Page selection, shell layout, configuration loading/error/retry/empty states, navigation, and served entries. |
| `SearchPage` — complete | Connect URL lifecycle, form submission, search hooks, results, and statistics. |
| `SearchForm` — complete | Query draft, native form submission, normalization, initial focus, and restoration. |
| `AdvancedSearchFields` — complete | Controlled disclosure, include/exclude path fields, ignore case, literal mode, and repository selection. |
| `RepositorySelect` — complete | Labeled native multi-select with controlled repository identifiers and a clear action. |
| `SearchStats` — complete | Client/server timing, file counts, exclusions navigation. |
| `SearchResults` — complete | Idle/loading/error/no-results/canceled handling and repository groups. |
| `ResultsToolbar` — complete | Expand/collapse all actions. |
| `RepositoryResults` — complete | Repository heading/display name, bulk file toggle, files, page control. |
| `FileResult` | Independent disclosure button, separate source link, generated badge, context blocks. |
| `MatchBlock` | One coalesced group of context lines. |
| `CodeLine` | Line-number source link, preserved text spacing, highlight segments. |
| `HighlightedText` | Safe text/`mark` rendering; no HTML interpolation. |
| `LoadMoreResults` — complete | Loaded/available file counts and per-repository pending, error, and retry controls. |
| `ExcludedFilesPage` — complete | Single-repository selection and `useRepoExclusions` orchestration. |
| `ExcludedFilesTable` — complete | Semantic filename/reason table and source links. |
| Shared `LoadingState`, `ErrorMessage`, `EmptyState` — complete | Loading live region, error alert with optional retry, and neutral empty-state text. |
| Shared `Icon` | Add when a component needs a reusable icon. |

Keep ordinary options, labels, and generated-file badges inline unless reuse warrants extraction. Avoid nesting links inside disclosure buttons or making an entire clickable header intercept source-link navigation.

## Styling and accessibility

Use `.module.css` for new components. The starter uses `.module.scss`; keep its current files until replaced, then remove unused starter styles. Sass is not required for the new component styles.

Global styles are limited to reset, tokens, font defaults, and document/root essentials. Put app layout in `AppShell.module.css`; remove starter-specific `#social`, broad heading/code rules, and demo styles when no longer used. Preserve the existing light/dark token direction while checking contrast for code, highlights, borders, and disabled controls.

Use flex/grid rather than floats/table layout for forms and toolbars. Code retains monospace text, nonwrapping whitespace, horizontal overflow within the result, and aligned line numbers. Forms and exclusions must work on narrow screens without making the whole document overflow.

Use native buttons/forms, explicit field labels, visible focus, `aria-expanded`/`aria-controls`, live search status, and alert semantics for errors. Retain query/advanced arrow-key navigation where useful without trapping focus or interfering with native select behavior; Enter submits through the form. Respect reduced motion. Use an existing suitable SVG icon asset or small accessible SVGs rather than the legacy icon font and bitmap loader.

## Independent work packages

These packages define ownership boundaries, not an instruction to start multiple agents. Each implementer should read this document, check the current working tree, and avoid modifying another package's files without coordination. Each handoff must list changed files, exports/props, tests run, and unresolved integration decisions.

### A. URL and form behavior

Own `searchParams.ts`, `useSearchUrlState.ts`, `SearchForm`, `AdvancedSearchFields`, `RepositorySelect`, and their styles/tests.

Dependencies: shared draft contract above, existing repository hooks and search action types. Can develop against callbacks without a rendered results tree.

Deliver: URL codec, normalized submission, controlled form, advanced disclosure, initial URL search and history integration contract. Ensure one owner executes URL-driven searches; handle StrictMode effect replay without duplicate active requests/history writes. Back/Forward restores both form and results; explicit submit adds one entry; initial load and history restoration add none.

Acceptance: legacy URLs including escaped characters/plus spaces work; active advanced options are visible on restore; all/none/invalid repository selection normalizes correctly after config loads; empty query does not send RPC; form edits do not change submitted results.

### B. Result transformation and source links

Own `matchBlocks.ts`, `highlighting.ts`, `resultOrder.ts`, `shared/repositoryLinks.ts`, `shared/formatters.ts`, and unit tests.

Dependencies: generated protobuf types, legacy helpers/tests. No React page dependency.

Deliver: exports matching shared contracts, typed fixtures, safe highlighting fallback, source links and display-name fallback, ordering and formatting.

Acceptance: overlapping context retains match flags; disjoint blocks stay separate; literal/ignore-case/inline flags work; unsupported patterns still render; zero-length matches terminate; source text containing HTML stays text; SSH/wiki/custom URL cases and revision/line anchors work; bigint counts and duration conversion are correct.

### C. Result presentation and interactions

Own results components, `expansion.ts`, their styles and component tests. Exclude `SearchPage` integration ownership.

Dependencies: B exports; existing `SearchState`, submitted request, and pagination/action contracts. Can start with typed fixtures and stub callbacks.

Deliver: all result/status components from the inventory, declarative expansion, generated defaults, stats and page controls.

Acceptance: submitted request drives highlighting; stable repository/file keys preserve expansion on page append; a new search resets expansion; repository/global actions affect file bodies; clicking file/line links does not toggle disclosure; page errors retain results and can retry; pending buttons prevent duplicate activation. New files use generated/non-generated defaults when no explicit bulk expansion choice applies; after an explicit bulk action, newly loaded files follow that choice.

### D. Excluded-files feature

Own `features/exclusions/` and tests/styles.

Dependencies: `useRepos`, `useRepoExclusions`, shared source-link helper. Can develop with injected client fixtures independently of search.

Deliver: accessible single-repository selector, table, back/home navigation callback or ordinary link, and loading/error/empty/retry states.

Acceptance: selecting another repository never displays the previous repository's rows as current; no selection sends no request; empty exclusions differ from unselected/loading; reason text and filenames render safely; filename links use the selected repository metadata.

### E. Shell, integration, and delivery

Own `App.tsx`, `app/`, global tokens/styles, navigation integration, README updates, and any necessary Vite/backend routing changes. Coordinate changes to `main.tsx`, existing providers/hooks, build files, or public metadata here.

Dependencies: integrate A–D through their documented exports. Establish a minimal shell and shared primitives early so other packages can import them without waiting for final layout.

Deliver: `SearchPage` composition, configuration retry/empty handling, page navigation, metadata, and served build. Keep routing small: only search and exclusions are required; do not add a router dependency without a concrete need.

Acceptance: direct `/excluded_files.html` navigation works in the new UI and Home returns to search; browser history works across pages; static requests and RPC endpoints retain their handlers. The current `AssetsV2` uses `http.FileServer` and does not provide arbitrary SPA fallback, so explicitly implement/test the exclusions entry or rewrite rather than assuming client routing is sufficient. Verify dev and embedded production paths. Preserve `/open_search.xml` discovery and availability when serving v2.

## Recommended implementation sequence

1. Establish shared contracts, fixtures, shared primitives, and minimal shell. Implement pure helpers (B).
2. Implement form/URL behavior (A), result components (C), and exclusions (D) against their interfaces.
3. Integrate search form and results in `SearchPage`; verify request snapshots, expansion, ordering, and page behavior together.
4. Integrate exclusions navigation, direct-entry serving, metadata, and responsive styling (E).
5. Complete verification and document any approved departures. Retire legacy assets only in a subsequent explicit cutover step.

## Component-by-component build order

For sequential implementation, follow the order below. Build the smallest result-rendering pieces first using typed fixtures, then connect forms and pages. The work packages above define ownership boundaries; this sequence defines the recommended order when building one component at a time.

| Order | Component | Dependencies and scope |
| --- | --- | --- |
| 1 | `HighlightedText` — complete | See implementation handoff below for exports, props, and verification. |
| 2 | `CodeLine` — complete | `HighlightedText` and source-link helper; line numbers and preserved whitespace. |
| 3 | `MatchBlock` — complete | See implementation handoff below; coalescing helper and block rendering. |
| 4 | `FileResult` — complete | See implementation handoff below; controlled disclosure, source link, generated badge, and context blocks. |
| 5 | `LoadMoreResults` — complete | See implementation handoff below; counts, pending state, and local retry. |
| 6 | `RepositoryResults` — complete | See implementation handoff below; controlled bulk toggle, file list, and pagination. |
| 7 | `ResultsToolbar` — complete | See implementation handoff below; results-wide expand/collapse callbacks. |
| 8 | `LoadingState`, `ErrorMessage`, `EmptyState` — complete | See implementation handoff below; shared status primitives. |
| 9 | `SearchResults` — complete | See implementation handoff below; status handling, repository ordering, and expansion reducer. |
| 10 | `SearchStats` — complete | See implementation handoff below; client/server timing, files opened, exclusions link, and shared formatters. |
| 11 | `RepositorySelect` — complete | See implementation handoff below; repository metadata and controlled multiple selection. |
| 12 | `AdvancedSearchFields` — complete | See implementation handoff below; disclosure, controlled search options, and restoration helper. |
| 13 | `SearchForm` — complete | See implementation handoff below; draft ownership, native form, and normalization. |
| 14 | `SearchPage` — complete | See implementation handoff below; composed search UI and URL/history lifecycle. |
| 15 | `ExcludedFilesTable` — complete | See implementation handoff below; semantic table and source links without a guessed revision. |
| 16 | `ExcludedFilesPage` — complete | See implementation handoff below; single-repository selection, request states, and Home navigation. |
| 17 | `AppShell` / `App` — complete | See implementation handoff below; both pages, navigation, configuration states, and served-entry integration. |

A minimal shell may be established earlier for development; finish its navigation and integration after the pages exist. `Icon` can be implemented when its first consumer needs it.

Before each component, implement only the helpers it needs, following the shared contracts above. Prepare typed fixtures for ordinary matches, overlapping context, generated files, and pagination failures. Components should be reviewable with fixtures before application state is connected.

For every step:

1. Implement the component with explicit props and a colocated CSS Module.
2. Verify its meaningful behavior in isolation, using the relevant acceptance criteria from its work package.
3. Integrate it into its parent when that parent is built.

Keep RPC calls out of result components. Connect search actions and state through `SearchPage` and the existing store; connect exclusions through `ExcludedFilesPage` and its existing hook. Derive highlights from the submitted request throughout the tree.

Steps 1–17 are complete. Continue with the parity review described in the final handoff; keep legacy as the default until an explicit cutover.

## Implementation status and handoff

### Completed: HighlightedText (step 1)

Changed/added files:

- `ui/src/features/search/highlighting.ts`: exports `HighlightOptions = { query: string; literalSearch?: boolean; ignoreCase?: boolean }`, `HighlightSegment = { text: string; isMatch: boolean }`, `compileHighlightPattern(options): RegExp | null`, and `segmentHighlights(text: string, pattern: RegExp | null): HighlightSegment[]`.
- `ui/src/features/search/components/HighlightedText.tsx`: named exports `HighlightedText` and `HighlightedTextProps = { text: string; pattern: RegExp | null }`.
- `ui/src/features/search/components/HighlightedText.module.css`: preserved nonwrapping whitespace, inherited font, and light/dark mark colors.
- Colocated `highlighting.test.ts` and `components/HighlightedText.test.tsx`: segmentation, regex/literal modes, ignore case, leading Go flags, invalid/unsupported patterns, zero-length matches, Unicode, regex state isolation, safe HTML text, and rerender coverage.
- `ui/plan.md`: completion status and integration contract.

Integration contract:

- Compile a pattern from the **submitted request** once in the results owner (memoize on query/literalSearch/ignoreCase), then pass it down. Do not derive it from the form draft.
- `CodeLine` should render `<HighlightedText text={line.content} pattern={line.isMatch ? pattern : null} />`. Context lines must receive null.
- Empty queries and patterns that JavaScript cannot compile produce null; leading Go `(?i)`, `(?m)`, `(?s)` groups are converted like the legacy helper. Other syntax is used only if the runtime compiles it; this is not a full Go regex translator.
- Segmentation clones the pattern, leaving its `lastIndex` untouched. Empty matches produce no marks and advance safely. Text is rendered through React text nodes; HTML is never interpolated.
- The span preserves whitespace and inherits its parent's font. `CodeLine`/`MatchBlock` still own monospace typography, aligned numbers, and the horizontal scrolling container. Do not add per-line scrolling.
- App integration waits for the parent components; the configuration-only starter App remains as described above.

Verification completed: repository-root `make` (TypeScript, Vite, and Go binary builds), `npm test --prefix ui` (7 files, 52 tests passed), and `npm run lint --prefix ui` (passed). No browser layout checks or Go test suite were run for this isolated component.

### Completed: CodeLine (step 2)

Changed/added files:

- `ui/src/features/search/components/CodeLine.tsx`: named exports `CodeLine`, `CodeLineData = { number: number; content: string; isMatch: boolean }`, and `CodeLineProps = { line: CodeLineData; repo?: Repo | null; filename: string; revision?: string; pattern: RegExp | null }`.
- `ui/src/features/search/components/CodeLine.module.css`: monospace, nonwrapping flex rows, aligned number gutter, tab spacing, visible keyboard focus, and light/dark number colors.
- `ui/src/shared/repositoryLinks.ts`: `repositoryFileUrl(repo: Repo | null | undefined, filename: string, line?: number, revision?: string): string | undefined`.
- Colocated `CodeLine.test.tsx` and `repositoryLinks.test.ts`: revision/line links, custom templates, SSH URLs/ports, wiki paths, missing metadata, unsafe destinations, safe source text/whitespace, context highlighting suppression, rerendering, and empty lines.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- Pass repository metadata, result filename and indexed revision through the result tree. `CodeLine` performs no RPC or disclosure handling. Its only link is the number, with an accessible name including filename and line.
- Reuse/export the `CodeLineData` type from `CodeLine.tsx` in the upcoming coalescing helper; do not create a competing shape. A type-only import does not add a runtime React dependency.
- Pass the compiled submitted-search pattern down unchanged; only matching lines receive highlighting. Context and null-pattern lines remain plain text.
- `MatchBlock` owns one horizontal overflow container for the entire block. Rows use intrinsic width and do not scroll individually. If numbers exceed five digits, set `--code-line-number-width` on the block to the largest number's digit count in `ch` so all gutters stay aligned.
- Source URLs use generated `Repo.urlPattern.baseUrl` and `.anchor`; template variables are `{url}`, `{hostname}`, `{port}`, `{project}`, `{repo}`, `{path}`, `{rev}`, and `{anchor}`, plus `{line}`/`{filename}` in anchors. Values retain legacy raw encoding. Repeated variables are supported, and replacement values containing `$` remain literal.
- SSH normalization, `.git` stripping, wiki `.md` removal and anchor suppression follow legacy behavior. Missing URL/template, unresolved variables, and non-web schemes return undefined; CodeLine renders a plain number. Callers should use the same fallback for file links. No default hosting URL is invented.
- Display-name fallback is still pending in package B; `useRepos` was not changed. App integration waits for the parent components.

Verification completed: repository-root `make` (TypeScript, Vite, and Go binary builds completed; Go reported nonfatal sandbox warnings when writing module stat-cache metadata), `npm test --prefix ui` (9 files, 63 tests passed), and `npm run lint --prefix ui`. No browser layout checks or Go test suite were run for this isolated component.

### Completed: MatchBlock (step 3)

Changed/added files:

- `ui/src/features/search/matchBlocks.ts`: exports `coalesceMatches(matches: readonly LineMatch[]): CodeLineData[][]`, using the existing type from `components/CodeLine.tsx`.
- `ui/src/features/search/components/MatchBlock.tsx`: named exports `MatchBlock` and `MatchBlockProps = Omit<CodeLineProps, "line"> & { lines: readonly CodeLineData[] }`.
- `ui/src/features/search/components/MatchBlock.module.css`: one horizontal scrolling container, constrained width, and visible keyboard focus.
- Colocated `matchBlocks.test.ts` and `components/MatchBlock.test.tsx`: typed overlapping/disjoint/adjacent/contained/duplicate ranges, input immutability, blank lines/spacing, match flags, revision links, safe text, context highlighting suppression, gutter sizing, rerendering, and empty blocks.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- `coalesceMatches(file.matches)` returns blocks in source order, sorting a new list of ranges without mutating RPC data. Only overlapping ranges merge; adjacent non-overlapping ranges remain separate, preserving legacy behavior. Matching source text/flags take precedence over overlapping context. Blank lines and source whitespace remain intact.
- Render one `<MatchBlock>` per returned block, using its first line number as the block key. Pass `lines`, `filename`, optional `repo`/`revision`, and the compiled submitted-search `pattern`. MatchBlock does not coalesce or fetch data itself.
- The block forwards source metadata and pattern to CodeLine; context highlighting remains suppressed by CodeLine. No disclosure handling is attached to the block.
- MatchBlock owns horizontal overflow and sets `--code-line-number-width` to at least five characters, growing to the largest line-number digit count. It exposes a focusable region named with filename and line range so keyboard users can reach the scrolling container. Empty blocks render nothing.
- Keep the parent flex/grid item's minimum width at zero where needed so long lines scroll inside the block. Do not add per-line scrolling. Browser layout verification remains pending integration.
- App integration waits for FileResult and its parents; the starter App is unchanged.

Verification completed: repository-root `make` (TypeScript, Vite, and Go binary builds completed; Go reported nonfatal sandbox warnings writing module stat-cache metadata), `npm test --prefix ui` (11 files, 67 tests passed), and `npm run lint --prefix ui` (passed). No browser layout checks or Go test suite were run for this isolated component.

### Completed: FileResult (step 4)

Changed/added files:

- `ui/src/features/search/components/FileResult.tsx`: named exports `FileResult` and `FileResultProps = { file: FileMatch; repo?: Repo | null; revision?: string; pattern: RegExp | null; expanded: boolean; onToggle: () => void }`.
- `ui/src/features/search/components/FileResult.module.css`: constrained result width, wrapping filenames, separate disclosure/source controls, generated badge, focus indicators, block separators, and light/dark borders.
- Colocated `FileResult.test.tsx`: controlled disclosure, stable/unique control IDs, generated-file expansion, coalesced/disjoint context blocks, submitted highlights, revision-specific file/line links, source clicks independent of disclosure, missing metadata, empty matches, safe text, and rerendering.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- `RepositoryResults` should render one FileResult per file, keyed by filename within its repository. Supply generated `file`, repository metadata, the result's indexed `revision`, and the compiled submitted-search `pattern`.
- `expanded` is required and fully controlled. The results-tree expansion owner must default unseen files to `!file.autoGenerated`, reset on new submitted searches, retain states on page append, and apply repository/global bulk choices to newly loaded files. FileResult has no local expansion state or RPC calls; implementing the reducer remains pending.
- `onToggle()` receives no arguments; bind repository and filename in the parent callback. Only the native disclosure button invokes it. Filename and line links navigate independently; the header has no click handler. The button has an action/filename accessible name and stable unique `aria-controls`/`aria-expanded`.
- The controlled body remains in the DOM with `hidden` when collapsed, but its MatchBlocks are rendered only while expanded. Expanded files coalesce `file.matches` and render MatchBlock keyed by first line number, forwarding source metadata and pattern unchanged.
- Generated files always show the inline Generated badge, and respect the supplied expansion state. Missing/unsafe source URLs render plain filename text through the existing helper fallback.
- Parent flex/grid items must still use `min-width: 0` where needed. MatchBlock owns horizontal code scrolling. Browser layout verification and application integration remain pending; the starter App is unchanged.

Verification completed: repository-root `make` (TypeScript, Vite, and Go binary builds completed; Go reported nonfatal sandbox warnings writing module stat-cache metadata), `npm test --prefix ui` (12 files, 70 tests passed), and `npm run lint --prefix ui` (passed). No browser layout checks or Go test suite were run for this isolated component.

### Completed: LoadMoreResults (step 5)

Changed/added files:

- `ui/src/features/search/components/LoadMoreResults.tsx`: named exports `LoadMoreResults` and `LoadMoreResultsProps = { loadedFiles: number; availableFiles: number; pagination?: RepoPagination; onLoadMore: () => void }`. `RepoPagination` is imported as a type from the existing search store.
- `ui/src/features/search/components/LoadMoreResults.module.css`: wrapping controls, visible keyboard focus, disabled styling, and a locally styled light/dark error message.
- Colocated `LoadMoreResults.test.tsx`: file counts, pending status and disabled activation, count updates after loading, safe error text, retry callback, and missing/exhausted pagination (including a count shortfall).
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `RepositoryResults`, place the footer after the file list. Pass `loadedFiles={result.files.length}`, `availableFiles={result.filesWithMatch}`, the repository's `pagination` entry (`state.pagination.get(result.repo)` upstream), and a callback bound to that repository (`() => { void loadMore(result.repo); }` upstream). The callback is used for both load and retry; `LoadMoreResults` does not call hooks or RPCs.
- Keep the footer mounted during pending, error, and exhausted states. Counts remain visible and are announced through a status region. Only `pagination.hasMore` controls whether there is an action: do not infer it from counts, since an empty page can stop pagination before the reported total is reached. Counts represent files, not matching lines, and may reflect the server's matching-line cap.
- The native button is disabled while a page is pending. A failed page exposes a local alert with the store's error detail and a retry button when more pages are possible. Keep previously loaded files mounted on pending/error; a revision-change error directs users to run the search again. The search store still owns request deduplication, results, and retries.

Verification completed: repository-root `make` passed; `npm test --prefix ui` passed (13 files, 73 tests); `npm run lint --prefix ui` exited successfully with two warnings in unchanged `useRepoExclusions.ts` and `ConfigProvider.tsx`. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: RepositoryResults (step 6)

Changed/added files:

- `ui/src/features/search/components/RepositoryResults.tsx`: named exports `RepositoryResults` and `RepositoryResultsProps = { result: RepoSearchResult; repo?: Repo | null; pattern: RegExp | null; isFileExpanded: (file: FileMatch) => boolean; onToggleFile: (filename: string) => void; onSetAllExpanded: (expanded: boolean) => void; pagination?: RepoPagination; onLoadMore: () => void }`.
- `ui/src/features/search/components/RepositoryResults.module.css`: wrapping repository header, visible bulk-button focus, and width-constrained file list.
- Colocated `RepositoryResults.test.tsx`: heading fallbacks, indexed source links and submitted highlights, controlled individual and bulk actions, generated files, pending/retry, count updates, and stable file rows on append.
- `ui/src/shared/repositoryLinks.ts` and `repositoryLinks.test.ts`: shared `repositoryDisplayName(name: string, repo?: Repo | null): string` prefers the configured label, then derives the final owner/repository segments from the remote, then falls back to the identifier.
- `ui/src/useRepos.ts`, `ui/src/ConfigProvider.test.tsx`, and `ui/README.md`: reuse and document the shared fallback without changing the hook's API.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `SearchResults`, key `RepositoryResults` by `result.repo` and pass `getRepo(result.repo)`, the compiled submitted pattern, and `state.pagination.get(result.repo)`. Bind `onLoadMore` to `loadMore(result.repo)` for both initial page requests and retries. The repository component forwards the indexed revision and keys each file by filename.
- Bind `isFileExpanded`, `onToggleFile`, and `onSetAllExpanded` to the repository in the results-tree expansion owner. `isFileExpanded` must resolve both explicit choices and generated/non-generated defaults for each file. The repository action requests collapse when any file is expanded (including mixed states) and expand when none are expanded. It never hides the list or owns state; the ancestor is responsible for persisting bulk choices for future pages and resetting on a new search.
- The file list and footer remain mounted through page loads and failures. `LoadMoreResults` owns pending/error presentation and requests no data itself.

Verification completed: repository-root `make`, `npm test --prefix ui` (14 files, 82 tests), and `npm run lint --prefix ui` passed. Browser checks and the Go test suite were not run for this isolated component.

### Completed: ResultsToolbar (step 7)

Changed/added files:

- `ui/src/features/search/components/ResultsToolbar.tsx`: named exports `ResultsToolbar` and `ResultsToolbarProps = { onExpandAll: () => void; onCollapseAll: () => void }`.
- `ui/src/features/search/components/ResultsToolbar.module.css`: wrapping controls and visible keyboard focus.
- Colocated `ResultsToolbar.test.tsx`: accessible button names, independent callbacks, and no enclosing form submission.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `SearchResults`, render one toolbar above the repository groups when there are loaded files to control. Bind the callbacks to the results-tree global expansion actions. The toolbar uses two native buttons in a named group, with normal Tab navigation; it owns no expansion state and does not call RPCs.
- The callbacks expand/collapse file bodies only, leaving repository and file headings visible. Keep both actions available when the toolbar is shown: even if all loaded files already match the requested state, the explicit choice still applies to newly appended files. The results-tree owner must persist that choice and reset it on a new submitted search.

Verification completed: repository-root `make`, `npm test --prefix ui` (15 files, 83 tests), and `npm run lint --prefix ui` passed. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: LoadingState, ErrorMessage, and EmptyState (step 8)

Changed/added files (all components are in `ui/src/shared/components/`):

- `LoadingState.tsx`: named exports `LoadingState` and `LoadingStateProps = { message: string }`. The colocated CSS Module styles the decorative indicator and respects reduced motion. The test covers updates to a persistent live region.
- `ErrorMessage.tsx`: named exports `ErrorMessage` and `ErrorMessageProps = { message: string; onRetry?: () => void; retryLabel?: string }`. The colocated CSS Module provides light/dark styling and visible button focus. Tests cover safe alert text, optional retry, and button behavior inside forms.
- `EmptyState.tsx`: named exports `EmptyState` and `EmptyStateProps = { message: string }`. The colocated CSS Module wraps long text. The test covers neutral, caller-provided copy without alert or live-region semantics.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- Keep `LoadingState` mounted with `message=""` when not loading, then supply the loading message as state changes. Empty messages render an empty, unhidden `role="status"` region so assistive technologies can observe the update. The spinner is decorative and only animates when reduced motion and forced colors are not requested.
- Supply display-ready text to `ErrorMessage`; it doesn't accept or interpret RPC error objects. Pass `onRetry` only where a retry is available. The native button is outside the alert and its default label is `Retry`. The caller handles request state and retries.
- Use `EmptyState` for neutral copy such as idle guidance or no results. It does not announce updates on its own; the consuming page/results tree owns any outcome announcements and should avoid duplicate live regions. Shared status primitives do not fetch or choose which state to show. Existing per-repository pagination remains local to `LoadMoreResults`.

Verification completed: repository-root `make`, `npm test --prefix ui` (18 files, 88 tests), and `npm run lint --prefix ui` passed. Browser and assistive-technology checks, the Go test suite, and application integration were not run for these isolated components.

### Completed: SearchResults (step 9)

Changed/added files:

- `ui/src/features/search/components/SearchResults.tsx` and `SearchResults.module.css`: named exports `SearchResults` and `SearchResultsProps`. Props are `state: Pick<SearchState, "status" | "request" | "results" | "error" | "pagination">`, `getRepo(name): Repo | null | undefined`, `onLoadMore(repo): void`, and optional `onRetry(): void`. Composes shared status components, stable repository groups, and the bulk toolbar.
- `ui/src/features/search/resultOrder.ts`: `initialRepositoryOrder(results: readonly RepoSearchResult[]): string[]` sorts by initial returned file count descending, then repository identifier via `localeCompare`, without mutating the RPC data.
- `ui/src/features/search/expansion.ts`: exports `ExpansionState`, `ExpansionAction`, `initialExpansion`, `expansionReducer`, and `isFileExpanded(state, repo, file)`. File overrides take precedence over repository choice, global choice, and finally the generated-file default. Repository bulk actions replace that repository's file overrides; global actions replace all overrides.
- Colocated `SearchResults.test.tsx`, `resultOrder.test.ts`, and `expansion.test.ts`: status/live-region transitions, submitted highlights and revision links, same-query reset, stable ordering and file identity, generated defaults, bulk choices across pages, and per-repository pending/error/retry behavior.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `SearchPage`, pass the `useSearchState()` snapshot directly (in particular, do not clone `state.request`); request identity resets expansion and ordering, even on another submission with the same options. Pages reuse the request object and update only existing repository groups. Pass `getRepo` from `useRepos()` and `onLoadMore={loadMore}` from `useSearchActions()`. SearchResults sends no RPCs and owns neither URL nor form state.
- The optional `onRetry` is for initial search failures, not pagination. If exposed by the page, retry the submitted options rather than the form draft or a new URL/history entry. The store publishes the failure details; the results component presents them. Page errors stay in their own repository and retry through `onLoadMore(repo)`.
- Keep `SearchResults` mounted during search state transitions so its live regions can announce progress and outcomes. Results compile one pattern from submitted query/literal/ignore-case options. The toolbar appears only when at least one file is loaded; it changes file bodies, not repository or file headers.
- Overall statistics, configuration state, production layout, and page navigation are still outside this component. The starter App and search store are unchanged.

Verification completed: repository-root `make`, `npm test --prefix ui` (21 files, 95 tests), and `npm run lint --prefix ui` passed. Browser and assistive-technology checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: SearchStats (step 10)

Changed/added files:

- `ui/src/features/search/components/SearchStats.tsx` and `SearchStats.module.css`: named exports `SearchStats` and `SearchStatsProps = { elapsedMs?: number; stats?: SearchStatsData; exclusionsHref: string }`, where `SearchStatsData` is the generated `SearchStats` message. Uses a wrapping description list for client time, server time, and files opened, plus a native exclusions link.
- `ui/src/shared/formatters.ts`: `durationToMilliseconds(duration: Duration): number` combines seconds and fractional milliseconds from nanoseconds. `formatMilliseconds(milliseconds: number): string` groups digits and displays up to two decimal places with an `ms` suffix. `formatCount(count: number | bigint): string` groups digits without converting bigint counts to numbers. Display formatting uses `en-US`.
- Colocated `SearchStats.test.tsx` and `formatters.test.ts`: independent client/server values, duration conversion and display rounding, exact uint64 counts, zero versus missing values, and exclusions navigation without statistics.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `SearchPage`, render `<SearchStats elapsedMs={state.elapsedMs} stats={state.stats} exclusionsHref="/excluded_files.html" />` using the existing search snapshot. The store provides the initial timing and statistics and preserves them across pagination. Pass these through even when the completed search has no matching files; do not gate statistics on repository results.
- Missing metrics are omitted individually and zero values are displayed. Keep the component available even before a search so exclusions remain reachable. The caller supplies the destination; the native link navigates normally, and shell integration still owns serving `/excluded_files.html` and verifying Back/Forward. No app, store, or server wiring changed in this step.

Verification completed: repository-root `make`, `npm test --prefix ui` (23 files, 101 tests), and `npm run lint --prefix ui` passed. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: RepositorySelect (step 11)

Changed/added files:

- `ui/src/features/search/components/RepositorySelect.tsx`: named exports `RepositorySelect` and `RepositorySelectProps = { repos: readonly Repo[]; value: readonly string[]; onChange: (value: string[]) => void }`. Renders a labeled native multi-select with a hint that no selection searches all repositories. Options keep configuration order, use repository identifiers as values, and use the shared display-name fallback as labels.
- `ui/src/features/search/components/RepositorySelect.module.css`: width-constrained field, normal wrapping for the hint and clear action, and visible focus styling without replacing native select behavior.
- Colocated `RepositorySelect.test.tsx`: label/hint association, label fallbacks, selection by identifier, all-selected and no-selection payloads, controlled updates, clear-button focus and non-submission, and late repository configuration.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `AdvancedSearchFields`, pass repositories supplied by the page and bind `value` to `draft.repos`. Use `onChange` to update that draft field only. The component never fetches configuration, submits a search, or changes URL/history. Do not remap display labels to identifiers or intercept the native select's keyboard events.
- Both ordinary deselection and the explicit **Clear repository selection** button emit `[]`; the button returns focus to the select. Selecting every option emits every identifier in option order. The form/URL layer still owns normalization, including all-selected-to-`[]` and filtering invalid identifiers after config is known.
- When `repos` is empty the control is disabled and emits no changes on render. On config arrival it displays any matching identifiers still supplied by its parent. The parent owns empty-config/loading/error states and must retain restored draft values until it can normalize them. No app wiring changed.

Verification completed: repository-root `make`, `npm test --prefix ui` (24 files, 105 tests), and `npm run lint --prefix ui` passed. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: AdvancedSearchFields (step 12)

Changed/added files:

- `ui/src/features/search/components/AdvancedSearchFields.tsx` and `AdvancedSearchFields.module.css`: named exports `AdvancedSearchFields` and `AdvancedSearchFieldsProps = { repos: readonly Repo[]; value: AdvancedSearchOptions; onChange: (patch: Partial<AdvancedSearchOptions>) => void; expanded: boolean; onExpandedChange: (expanded: boolean) => void }`. Renders a native disclosure button, labeled path regex inputs and checkboxes, and the existing controlled `RepositorySelect`.
- `ui/src/features/search/advancedSearchOptions.ts`: `AdvancedSearchOptions` contains the five non-query `SearchDraft` fields: `fileRegexp`, `excludeFileRegexp`, `ignoreCase`, `literalSearch`, and `repos`. `hasAdvancedSearchOptions(value): boolean` checks whether a restored draft has nonblank paths, an enabled checkbox, or a nonempty repository selection, even if repository metadata has not loaded.
- Colocated `AdvancedSearchFields.test.tsx`: disclosure accessibility, non-submission, value retention across toggles, one-field patches, native select keyboard behavior, restored controlled options, and the restoration predicate.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In `SearchForm`, pass the draft as `value` and merge `onChange` patches into the current draft without modifying `query`. The child does not trim or validate paths or normalize repository selection. Form submission owns normalization; neither field edits nor disclosure changes issue requests.
- Keep `expanded` in `SearchForm` and pass its setter as `onExpandedChange`. Initialize it with `hasAdvancedSearchOptions(initialDraft)` and recompute it when an incoming URL restoration replaces the draft. Do not derive it from every draft edit: the user must be able to collapse the panel while keeping active options. The disclosure hides its fields from the accessibility tree without clearing values; it is not a submit button. Preserve native select keyboard behavior and the form's normal Enter submission.
- The starter App, URL handling, and RPC lifecycle are unchanged.

Verification completed: repository-root `make fmt`, `make`, `npm test --prefix ui` (25 files, 109 tests), and `npm run lint --prefix ui` passed. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: SearchForm (step 13)

Changed/added files:

- `ui/src/features/search/components/SearchForm.tsx` and `SearchForm.module.css`: named exports `SearchForm` and `SearchFormProps = { initialDraft: SearchDraft; repos?: readonly Repo[]; onSubmit: (draft: SearchDraft) => void }`. Provides a native search form with initial query focus, a controlled draft and disclosure, and normal form submission.
- `ui/src/features/search/searchParams.ts`: exports `SearchDraft = AdvancedSearchOptions & { query: string }` and `normalizeSearchDraft(draft, validRepoNames)`. Normalization trims query and both path regexes, filters unknown repository identifiers, deduplicates without changing the remaining selection order, and maps all selected to `[]`. URL codecs and `toSearchOptions` are still pending.
- Colocated `SearchForm.test.tsx` and `searchParams.test.ts`: initial focus, draft edits and submission snapshots, normalized text and selections, blank queries, same-value restorations, config delay, and disclosure reset.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- Pass the initial or restored URL draft as `initialDraft`. Keep its object identity stable across edits, explicit submissions, pagination, and ordinary rerenders. Provide a fresh object for each Back/Forward restoration, even if the values are the same: the form replaces its draft and recomputes disclosure visibility without remounting or refocusing. Initial URL and popstate search execution still belong to the URL hook, not the form.
- Pass `repos={config?.repos}` or an equivalent value that distinguishes unknown config (`undefined`, submission blocked) from an empty configured list (`[]`, shell owns the empty-config state). The form preserves restored selections and local edits while config loads, and normalizes them only on explicit submission.
- `onSubmit` receives a normalized snapshot, including a possible empty query. Treat empty as clearing submitted search state locally, not as an RPC. `SearchActions.search` already clears on an empty query; do not change the store's whitespace contract. Form edits do not submit anything, and the form does not write history or call RPCs.

Verification completed: repository-root `make fmt`, `make`, `npm test --prefix ui` (27 files, 115 tests), and `npm run lint --prefix ui` passed. Browser checks, the Go test suite, and application integration were not run for this isolated component.

### Completed: SearchPage (step 14)

Changed/added files:

- `ui/src/features/search/SearchPage.tsx` and `SearchPage.module.css`: named exports `SearchPage` and `SearchPageProps = { exclusionsHref?: string }` (defaults to `/excluded_files.html`). Composes `SearchForm`, `SearchStats`, and `SearchResults` under the existing providers. Initial error retry uses the submitted request snapshot without changing history; page loading/retry delegates to the store.
- `ui/src/features/search/hooks/useSearchUrlState.ts`: `useSearchUrlState(repos, { search, clear, completeEmptySearch })` returns `{ restoredDraft, submit }`. It is the sole owner of the location and `popstate`. Initial load and Back/Forward wait for configuration before running the latest location and never write history. Explicit normalized `submit(draft)` pushes one entry, preserves the pathname and fragment, and runs the search. An empty query clears without an RPC. Pending URL work is deferred past StrictMode effect replay and stale entries are ignored. If the RPC client is replaced, the hook replays the current URL once against the new store after its configuration loads, without writing history or resetting the form draft.
- `ui/src/features/search/searchParams.ts`: added `parseSearchParams(search)`, `serializeSearchParams(draft)` (encoded string without `?`), and `toSearchOptions(draft)`. Supports legacy boolean spellings, wildcard repositories, classic `+` spaces, and last-value precedence for repeated keys. The codec preserves draft text; normalization is separate. Serialization omits default/empty fields, writes true flags as `1`, and leaves pagination and statistics to the store.
- Colocated `SearchPage.test.tsx`, `hooks/useSearchUrlState.test.tsx`, and updated `searchParams.test.ts`: real Back/Forward in jsdom, StrictMode, late config and superseded restoration, explicit history writes, blank query clearing, retry, pagination and submitted highlights, statistics, and URL encoding. The client-replacement regression verifies replay of the last submitted URL against replacement config without losing unsaved form edits.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract:

- In shell integration, mount `<SearchPage />` under `ClientProvider`, `ConfigProvider`, and `SearchProvider` for the search route. The starter `App` is not wired yet. The shell owns configuration loading/error/retry/empty states and direct entry for `/excluded_files.html`; do not add another URL-driven search or `popstate` listener for search state.
- `restoredDraft` retains its identity through explicit submissions, config refreshes, and search updates. Each history restoration supplies a new snapshot so `SearchForm` replaces local edits. A restored URL draft can contain unknown repository IDs until config is known; only configured identifiers are sent over RPC, and the URL is not rewritten on restoration. Do not clone the submitted request for `SearchResults`.

Follow-ups: navigating Back to an empty search URL aborts a pending request without issuing another RPC. Forward reruns the submitted search, and a late response from the canceled request cannot overwrite its results. Initial and history-driven searches preserve whitespace in the query and both path regexes, while explicit form submission still trims them. Only a truly empty URL query clears the search; a whitespace-only URL query still runs. When no configured repository matches an explicit URL filter, the store's `completeEmptySearch` action completes locally with no results, aborting any pending work and preserving the submitted snapshot. Explicit form submission with no repository selected still searches all repositories.

Verification completed on the SearchPage PR branch (`ui/search-page`, #618): `make` passed, and `make test` (Go with race detection, 72 legacy UI tests, 130 v2 tests), `npm run lint --prefix ui`, and Prettier checks passed after the URL restoration follow-ups. Browser checks and shell/served-entry integration remain pending.

### Completed: ExcludedFilesTable (step 15)

Changed/added files:

- `ui/src/features/exclusions/ExcludedFilesTable.tsx` and `ExcludedFilesTable.module.css`: named exports `ExcludedFilesTable` and `ExcludedFilesTableProps = { exclusions: readonly Exclusion[]; repo?: Repo | null }`. The named table uses scoped column and row headers, preserves response order, and wraps long paths and reasons within the page. It renders filenames and reasons as React text.
- `ui/src/shared/repositoryLinks.ts`: `repositoryFileUrl` leaves `{rev}` unresolved if there is no revision, so templates requiring one return no link rather than a broken path. `GetExclusions` supplies no revision, so the standard `{url}/blob/{rev}/{path}{anchor}` template renders plain filenames. Custom templates that do not need a revision can still produce links; no branch is guessed and no line anchor is added.
- Colocated `ExcludedFilesTable.test.tsx` and updated `repositoryLinks.test.ts`: scoped headers, row order, links updating with repository metadata, fallbacks for missing/unsafe/revision-dependent links, and safe literal text.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract: use `<ExcludedFilesTable exclusions={exclusions} repo={getRepo(selectedRepo)} />` for nonempty exclusions belonging to the current selection. The table never selects a repository, calls RPC, or decides which loading/error/empty state to show. App and serving behavior are unchanged.

Verification completed: `make`, `make test` (Go with race detection, 72 legacy UI tests, 133 v2 tests), `npm run lint --prefix ui`, and Prettier on the changed source files passed. Browser layout and served-entry integration remain pending.

### Completed: ExcludedFilesPage (step 16)

Changed/added files:

- `ui/src/features/exclusions/ExcludedFilesPage.tsx` and `ExcludedFilesPage.module.css`: named exports `ExcludedFilesPage` and `ExcludedFilesPageProps = { homeHref?: string }`. The default Home link goes to `/`. The labeled native selector uses configured display names for labels and identifiers for values. It starts unselected, clears a selection removed from configuration, and passes only the current identifier to `useRepoExclusions`.
- Colocated `ExcludedFilesPage.test.tsx`: real providers under StrictMode, delayed configuration with no implicit request, distinct unselected/loading/empty states, removal of old rows while another repository loads, rejection of stale responses, current-repository filename links, error/retry, and Home link destinations.
- `ui/plan.md`: completion status and next-component handoff.

Integration contract: mount `<ExcludedFilesPage />` under the existing `ClientProvider` and `ConfigProvider` for the exclusions route. The page owns selection and exclusion request states, but leaves configuration loading/error/retry/empty messaging to the shell; the selector is disabled when there are no repositories. The Home link is ordinary browser navigation and accepts an explicit search destination if needed. The page does not handle route selection or history, and neither app mounting nor serving was changed.

Verification completed: `make`, `make test` (Go with race detection, 72 legacy UI tests, 136 v2 tests), `npm run lint --prefix ui`, and Prettier on the new files passed. Browser layout and served-entry integration remain pending.

### Completed: AppShell / App (step 17)

Changed/added files:

- `ui/src/App.tsx` chooses the page by document pathname. `ui/src/app/AppShell.tsx` exports `AppShell({ isExclusions, homeHref, exclusionsHref, children })` and owns configuration loading, error/retry, and empty states. Before there are configured repositories it offers a link to the other page and does not mount either feature (no search or exclusions RPC). With usable config it renders the selected page and keeps it mounted during config refreshes that retain repositories. `ConfigProvider` still owns the document title; `main.tsx` still bootstraps the same providers under StrictMode.
- `ui/src/app/AppShell.module.css`, `ui/src/styles/{global,tokens}.css`, and `ui/src/main.tsx` replace the unused starter Sass with scoped layout, light/dark document tokens, and focus styling. `ui/src/App.test.tsx` exercises both routes under the real providers with an injected client, including config retry, one URL-triggered search, and navigation with empty config.
- `ui/{index.html,excluded_files.html,vite.config.ts}` define two Vite HTML entries that share the bootstrap and advertise the favicon and OpenSearch. Vite uses MPA mode and the built files are served directly by `AssetsV2`; there is no SPA catch-all. Ordinary links handle cross-page navigation. **Home** goes to `/`, while Back can return to the prior shareable URL. Within search, `useSearchUrlState` remains the sole owner of `popstate` and URL-triggered searches.
- `internal/cmd/houndd/cmd_root.go` adds opt-in `--uiv2` for embedded assets. `--uiv2-dev=ui:5173` starts Vite and takes precedence over `--uiv2` if both are specified. Neither changes the unflagged legacy default. `internal/{ui/open_search.go,web/web.go}` serve the v2 OpenSearch description at the Hound origin in both modes without sending it through Vite or changing existing RPC/static routing. `internal/web/ui_test.go` covers embedded HTML entries, referenced assets, missing paths, OpenSearch XML, and RPC dispatch.
- `ui/README.md` documents both launch modes and navigation; this plan records the handoff.

Verification completed: `make`, `make test` (Go with race detection, 72 legacy UI tests, 145 v2 tests), `npm run lint --prefix ui`, and Prettier on changed UI source passed. HTTP smoke checks against real embedded, Vite-proxied, and unflagged legacy servers verified both entry URLs, `/open_search.xml`, the favicon, and missing static assets. Headless Chromium checks with a local indexed fixture passed in both v2 modes: direct shared search, Enter submission and Back/Forward, keyboard Tab/focus and exclusions selection, cross-page Back/Forward, direct exclusions entry and Home, custom file/line/exclusion links, a 320px viewport without document overflow, keyboard horizontal scrolling of a long code line, light/dark backgrounds, and a non-animating loading spinner under reduced motion. These checks did not exercise browser-native OpenSearch registration or assistive technology.

Follow-up verification: `make validate` passed end to end (Go race tests, 72 legacy UI tests, 145 v2 tests, Go lint with zero issues, and v2 lint).

### Next: parity review before any cutover

Start from `ui/app-shell` if step 17 is not in `main`. Review the full behavioral checklist against a representative deployment (including real repository URL templates and large result sets), confirm browser-native OpenSearch and assistive-technology behavior, and assess whether the legacy advanced-field arrow shortcuts are still needed alongside native keyboard navigation. Keep the documented bounded pagination and stable initial result ordering unless explicitly revisiting those choices. Do not change the default UI or retire legacy assets as part of parity fixes; that is a separate explicit decision.

## Verification and completion

Follow `ui/README.md`: run `make` at the repository root before standalone npm build commands; the build installs dependencies, generates types, and builds assets. Development: `make && bin/houndd --uiv2-dev=ui:5173`. Embedded preview: `make && bin/houndd --uiv2`.

- Unit tests: URL round trips/normalization, match merging, regex segmentation, URL templates, ordering, duration/count formatting, expansion reducer.
- Component/integration tests: injectable client through existing providers, form/URL restoration, status transitions, generated-file defaults, bulk toggles, pagination retry, configuration retry, exclusions selection races. Reuse existing store tests rather than duplicating implementation details.
- Run `npm test` and `npm run lint` in `ui`; run the documented build flow and relevant Go tests for serving/routing changes. `make test` covers Go, legacy UI tests, and new UI tests for the final integration pass.
- Browser checks: direct shared search URL, Back/Forward, exclusions direct entry and return, custom source links, keyboard-only operation, narrow screens, long source lines, light/dark styling, and reduced motion.

Completion means the parity checklist passes, the two intentional differences are reflected in UI wording/tests, existing provider/store tests still pass, the Go-served production bundle works, and README instructions describe the final navigation/development flow. Record actual commands/results in the implementation handoff; do not claim checks that were not run.
