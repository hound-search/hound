import { create } from "@bufbuild/protobuf";
import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import type { Client } from "./client";
import { SearchRequestSchema } from "./gen/hound_pb";
import type {
    RepoSearchResult,
    SearchRequest,
    SearchStats,
} from "./gen/hound_pb";

/** Pagination starts at zero. Other options retain their RPC semantics. */
export type SearchOptions = Omit<
    MessageInitShape<typeof SearchRequestSchema>,
    "query" | "fileOffset" | "$typeName"
> & {
    query: string;
};

export const MAX_LOAD_MORE_FILES = 2000;

export type RepoPagination = {
    isLoading: boolean;
    error: ConnectError | undefined;
    hasMore: boolean;
};

export type SearchState = {
    status: "idle" | "loading" | "success" | "error" | "canceled";
    request: SearchRequest | undefined;
    results: RepoSearchResult[];
    stats: SearchStats | undefined;
    elapsedMs: number | undefined;
    error: ConnectError | undefined;
    pagination: ReadonlyMap<string, RepoPagination>;
};

export type SearchActions = {
    /** Empty queries clear results without sending an RPC. Errors are exposed in state. */
    search: (options: SearchOptions) => Promise<void>;
    /** Completes a search locally when its explicit scope matches no repositories. */
    completeEmptySearch: (options: SearchOptions) => void;
    clear: () => void;
    cancel: () => void;
    /** Retries a failed page; duplicate calls for a pending page are ignored. */
    loadMore: (repo: string) => Promise<void>;
};

function initialState(): SearchState {
    return {
        status: "idle",
        request: undefined,
        results: [],
        stats: undefined,
        elapsedMs: undefined,
        error: undefined,
        pagination: new Map(),
    };
}

function snapshotRequest(options: SearchOptions): SearchRequest {
    return create(SearchRequestSchema, {
        ...options,
        fileOffset: 0,
        fileLimit: options.fileLimit ?? 20,
        includeStats: options.includeStats ?? true,
        repos: [...(options.repos ?? [])],
    });
}

/** One store per provider/client. Synchronous snapshots also guard batched action calls. */
export function createSearchStore(client: Client) {
    let state = initialState();
    const listeners = new Set<() => void>();
    let searchController: AbortController | undefined;
    const pageControllers = new Map<string, AbortController>();

    function publish(next: SearchState) {
        state = next;
        listeners.forEach((listener) => listener());
    }

    function abortRequests() {
        searchController?.abort();
        searchController = undefined;
        pageControllers.forEach((controller) => controller.abort());
        pageControllers.clear();
    }

    function setPage(repo: string, page: RepoPagination) {
        const pagination = new Map(state.pagination);
        pagination.set(repo, page);
        publish({ ...state, pagination });
    }

    const actions: SearchActions = {
        clear() {
            abortRequests();
            publish(initialState());
        },
        completeEmptySearch(options) {
            abortRequests();
            publish({
                ...initialState(),
                status: "success",
                request: snapshotRequest(options),
            });
        },
        cancel() {
            abortRequests();
            const pagination = new Map(state.pagination);
            pagination.forEach((page, repo) =>
                pagination.set(repo, { ...page, isLoading: false })
            );
            publish({
                ...state,
                status: state.status === "loading" ? "canceled" : state.status,
                pagination,
            });
        },
        async search(options) {
            abortRequests();
            if (options.query === "") {
                publish(initialState());
                return;
            }
            // Create a snapshot so later form edits cannot change pagination options.
            const request = snapshotRequest(options);
            const controller = new AbortController();
            searchController = controller;
            const started = performance.now();
            publish({ ...initialState(), status: "loading", request });
            try {
                const response = await client.search(request, {
                    signal: controller.signal,
                });
                if (controller.signal.aborted) return;
                publish({
                    status: "success",
                    request,
                    results: response.results,
                    stats: response.stats,
                    elapsedMs: performance.now() - started,
                    error: undefined,
                    pagination: new Map(
                        response.results.map((result) => [
                            result.repo,
                            {
                                isLoading: false,
                                error: undefined,
                                hasMore:
                                    result.files.length < result.filesWithMatch,
                            },
                        ])
                    ),
                });
            } catch (error) {
                if (!controller.signal.aborted) {
                    publish({
                        ...state,
                        status: "error",
                        error: ConnectError.from(error),
                    });
                }
            } finally {
                if (searchController === controller)
                    searchController = undefined;
            }
        },
        async loadMore(repo) {
            const request = state.request;
            const result = state.results.find((result) => result.repo === repo);
            const page = state.pagination.get(repo);
            if (
                !request ||
                !result ||
                !page?.hasMore ||
                pageControllers.has(repo)
            )
                return;

            const controller = new AbortController();
            pageControllers.set(repo, controller);
            setPage(repo, { ...page, isLoading: true, error: undefined });
            try {
                const response = await client.search(
                    {
                        ...request,
                        repos: [repo],
                        fileOffset: result.files.length,
                        fileLimit: Math.min(
                            MAX_LOAD_MORE_FILES,
                            result.filesWithMatch - result.files.length
                        ),
                        includeStats: false,
                    },
                    { signal: controller.signal }
                );
                if (controller.signal.aborted) return;
                const next = response.results.find(
                    (result) => result.repo === repo
                );
                if (next && next.revision !== result.revision) {
                    throw new ConnectError(
                        "Repository revision changed; run the search again",
                        Code.FailedPrecondition
                    );
                }
                const files = [...result.files, ...(next?.files ?? [])];
                const pagination = new Map(state.pagination);
                pagination.set(repo, {
                    isLoading: false,
                    error: undefined,
                    hasMore:
                        !!next?.files.length &&
                        files.length < next.filesWithMatch,
                });
                publish({
                    ...state,
                    results: state.results.map((current) =>
                        current.repo === repo
                            ? {
                                  ...result,
                                  files,
                                  filesWithMatch:
                                      next?.filesWithMatch ??
                                      result.filesWithMatch,
                              }
                            : current
                    ),
                    pagination,
                });
            } catch (error) {
                if (!controller.signal.aborted) {
                    setPage(repo, {
                        ...page,
                        isLoading: false,
                        error: ConnectError.from(error),
                    });
                }
            } finally {
                if (pageControllers.get(repo) === controller)
                    pageControllers.delete(repo);
            }
        },
    };

    return {
        actions,
        getSnapshot: () => state,
        subscribe(listener: () => void) {
            listeners.add(listener);
            return () => {
                listeners.delete(listener);
            };
        },
    };
}
