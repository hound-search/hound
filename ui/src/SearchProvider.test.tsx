import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "./client";
import { createClient } from "./client";
import { ClientProvider } from "./ClientProvider";
import type { SearchResponse } from "./gen/hound_pb";
import { SearchResponseSchema } from "./gen/hound_pb";
import { SearchProvider } from "./SearchProvider";
import { createSearchStore } from "./searchStore";
import { useSearch, useSearchActions, useSearchState } from "./useSearch";

afterEach(cleanup);

function deferred() {
    let resolve!: (response: SearchResponse) => void;
    let reject!: (error: unknown) => void;
    const promise = new Promise<SearchResponse>((res, rej) => {
        resolve = res;
        reject = rej;
    });
    return { promise, resolve, reject };
}

function response(
    repo = "hound",
    filenames = ["one.go"],
    total = 3,
    revision = "v1"
) {
    return create(SearchResponseSchema, {
        results: [
            {
                repo,
                revision,
                filesWithMatch: total,
                files: filenames.map((filename) => ({ filename })),
            },
        ],
        stats: { filesOpened: 42n, duration: { seconds: 1n, nanos: 0 } },
    });
}

function setup() {
    const search = vi.fn<Client["search"]>();
    const client = { ...createClient(), search };
    return { search, client, store: createSearchStore(client) };
}

describe("search state", () => {
    it("snapshots options and requests the first page with statistics", async () => {
        const { search, store } = setup();
        expect(store.getSnapshot().status).toBe("idle");
        const pending = deferred();
        search.mockReturnValue(pending.promise);
        const repos = ["hound"];
        const task = store.actions.search({
            query: "hello",
            repos,
            ignoreCase: true,
            literalSearch: true,
            fileRegexp: "go$",
            excludeFileRegexp: "test",
            linesOfContext: 0,
            maxResults: -1,
        });
        repos.push("other");
        expect(store.getSnapshot().status).toBe("loading");
        expect(search.mock.calls[0][0]).toMatchObject({
            query: "hello",
            repos: ["hound"],
            ignoreCase: true,
            literalSearch: true,
            fileRegexp: "go$",
            excludeFileRegexp: "test",
            linesOfContext: 0,
            maxResults: -1,
            fileOffset: 0,
            fileLimit: 20,
            includeStats: true,
        });
        const data = response();
        pending.resolve(data);
        await task;
        expect(store.getSnapshot()).toMatchObject({
            status: "success",
            results: data.results,
            stats: data.stats,
        });
        expect(store.getSnapshot().elapsedMs).toBeGreaterThanOrEqual(0);
    });

    it("preserves explicit zero and false options and omitted server defaults", async () => {
        const { search, store } = setup();
        search.mockResolvedValue(response("hound", ["one"], 1));
        await store.actions.search({
            query: " ",
            fileLimit: 0,
            includeStats: false,
        });
        expect(search.mock.calls[0][0]).toMatchObject({
            fileLimit: 0,
            includeStats: false,
            repos: [],
        });
        expect(search.mock.calls[0][0].maxResults).toBeUndefined();
        expect(search.mock.calls[0][0].linesOfContext).toBeUndefined();
        expect(store.getSnapshot().pagination.get("hound")?.hasMore).toBe(
            false
        );
    });

    it("clears empty queries without RPC and accepts empty successful results", async () => {
        const { search, store } = setup();
        search.mockResolvedValue(create(SearchResponseSchema));
        await store.actions.search({ query: "nothing" });
        expect(store.getSnapshot().status).toBe("success");
        expect(store.getSnapshot().results).toEqual([]);
        await store.actions.search({ query: "" });
        expect(search).toHaveBeenCalledTimes(1);
        expect(store.getSnapshot().status).toBe("idle");
        expect(store.getSnapshot().request).toBeUndefined();
    });

    it("completes a search with no matching repositories locally and aborts pending work", async () => {
        const { search, store } = setup();
        const pending = deferred();
        search.mockReturnValue(pending.promise);
        const task = store.actions.search({ query: "previous" });
        store.actions.completeEmptySearch({ query: "new", repos: ["removed"] });
        expect(search.mock.calls[0][1]?.signal?.aborted).toBe(true);
        pending.resolve(response());
        await task;
        expect(search).toHaveBeenCalledTimes(1);
        expect(store.getSnapshot()).toMatchObject({
            status: "success",
            request: { query: "new", repos: ["removed"] },
            results: [],
            stats: undefined,
            elapsedMs: undefined,
        });
        expect(store.getSnapshot().pagination.size).toBe(0);
    });

    it("aborts older searches and ignores stale successes and errors", async () => {
        const { search, store } = setup();
        const first = deferred();
        const second = deferred();
        search
            .mockReturnValueOnce(first.promise)
            .mockReturnValueOnce(second.promise)
            .mockResolvedValueOnce(response());
        const a = store.actions.search({ query: "a" });
        const b = store.actions.search({ query: "b" });
        await store.actions.search({ query: "c" });
        first.resolve(response("old"));
        second.reject(new Error("stale failure"));
        await Promise.all([a, b]);
        expect(search.mock.calls[0][1]?.signal?.aborted).toBe(true);
        expect(search.mock.calls[1][1]?.signal?.aborted).toBe(true);
        expect(store.getSnapshot().request?.query).toBe("c");
        expect(store.getSnapshot().results[0].repo).toBe("hound");
        expect(store.getSnapshot().error).toBeUndefined();
    });

    it("exposes typed search errors and allows resubmission", async () => {
        const { search, store } = setup();
        const error = new ConnectError("bad expression", Code.InvalidArgument);
        search.mockRejectedValueOnce(error).mockResolvedValueOnce(response());
        await store.actions.search({ query: "[" });
        expect(store.getSnapshot()).toMatchObject({ status: "error", error });
        await store.actions.search({ query: "fixed" });
        expect(store.getSnapshot().status).toBe("success");
        expect(store.getSnapshot().error).toBeUndefined();
    });

    it("cancels pending searches and clears all submitted state", async () => {
        const { search, store } = setup();
        const pending = deferred();
        search.mockReturnValue(pending.promise);
        const task = store.actions.search({ query: "test" });
        store.actions.cancel();
        expect(store.getSnapshot().status).toBe("canceled");
        expect(store.getSnapshot().error).toBeUndefined();
        store.actions.clear();
        pending.resolve(response());
        await task;
        expect(store.getSnapshot().status).toBe("idle");
        expect(store.getSnapshot().results).toEqual([]);
        expect(store.getSnapshot().stats).toBeUndefined();
    });
});

describe("repository pagination", () => {
    it("appends pages, preserves statistics, and prevents duplicate/exhausted requests", async () => {
        const { search, store } = setup();
        search.mockResolvedValueOnce(response());
        await store.actions.search({
            query: "hi",
            fileLimit: 1,
            ignoreCase: true,
        });
        const stats = store.getSnapshot().stats;
        const pending = deferred();
        search.mockReturnValueOnce(pending.promise);
        const task = store.actions.loadMore("hound");
        await store.actions.loadMore("hound");
        await store.actions.loadMore("missing");
        expect(search).toHaveBeenCalledTimes(2);
        expect(store.getSnapshot().pagination.get("hound")?.isLoading).toBe(
            true
        );
        expect(search.mock.calls[1][0]).toMatchObject({
            query: "hi",
            repos: ["hound"],
            fileOffset: 1,
            fileLimit: 2,
            includeStats: false,
            ignoreCase: true,
        });
        pending.resolve(response("hound", ["two.go"], 2));
        await task;
        expect(
            store.getSnapshot().results[0].files.map((file) => file.filename)
        ).toEqual(["one.go", "two.go"]);
        expect(store.getSnapshot().pagination.get("hound")?.hasMore).toBe(
            false
        );
        expect(store.getSnapshot().stats).toBe(stats);
        await store.actions.loadMore("hound");
        expect(search).toHaveBeenCalledTimes(2);
    });

    it("loads the remaining files in batches of at most 2000", async () => {
        const { search, store } = setup();
        search
            .mockResolvedValueOnce(response("hound", ["one.go"], 2002))
            .mockResolvedValueOnce(response("hound", ["two.go"], 2002))
            .mockResolvedValueOnce(response("hound", ["three.go"], 2002));
        await store.actions.search({ query: "test" });
        await store.actions.loadMore("hound");
        await store.actions.loadMore("hound");

        expect(
            search.mock.calls.map(([request]) => [
                request.fileOffset,
                request.fileLimit,
            ])
        ).toEqual([
            [0, 20],
            [1, 2000],
            [2, 2000],
        ]);
    });

    it("loads repository pages concurrently and retries errors without discarding matches", async () => {
        const { search, store } = setup();
        search.mockResolvedValueOnce(
            create(SearchResponseSchema, {
                results: [...response("a").results, ...response("b").results],
            })
        );
        await store.actions.search({ query: "test" });
        const a = deferred();
        const b = deferred();
        search.mockReturnValueOnce(a.promise).mockReturnValueOnce(b.promise);
        const tasks = [
            store.actions.loadMore("a"),
            store.actions.loadMore("b"),
        ];
        b.resolve(response("b", ["two.go"]));
        a.reject(new Error("offline"));
        await Promise.all(tasks);
        expect(store.getSnapshot().results[1].files).toHaveLength(2);
        expect(store.getSnapshot().results[0].files).toHaveLength(1);
        expect(
            store.getSnapshot().pagination.get("a")?.error?.message
        ).toContain("offline");
        expect(store.getSnapshot().error).toBeUndefined();
        search.mockResolvedValueOnce(response("a", ["two.go"]));
        await store.actions.loadMore("a");
        expect(search.mock.calls[3][0].fileOffset).toBe(1);
        expect(store.getSnapshot().results[0].files).toHaveLength(2);
        expect(store.getSnapshot().pagination.get("a")?.error).toBeUndefined();
    });

    it("aborts pagination on cancel and on a new search, ignoring late pages", async () => {
        const { search, store } = setup();
        search.mockResolvedValueOnce(response());
        await store.actions.search({ query: "old" });
        const first = deferred();
        const second = deferred();
        search
            .mockReturnValueOnce(first.promise)
            .mockReturnValueOnce(second.promise);
        const a = store.actions.loadMore("hound");
        store.actions.cancel();
        expect(store.getSnapshot().pagination.get("hound")?.isLoading).toBe(
            false
        );
        const b = store.actions.loadMore("hound");
        search.mockResolvedValueOnce(response("new"));
        await store.actions.search({ query: "new" });
        first.reject(new Error("canceled"));
        second.resolve(response("hound", ["stale.go"]));
        await Promise.all([a, b]);
        expect(search.mock.calls[1][1]?.signal?.aborted).toBe(true);
        expect(search.mock.calls[2][1]?.signal?.aborted).toBe(true);
        expect(store.getSnapshot().results[0].repo).toBe("new");
        expect(store.getSnapshot().pagination.has("hound")).toBe(false);
    });

    it("stops on empty pages and reports revision changes without mixing results", async () => {
        const { search, store } = setup();
        search
            .mockResolvedValueOnce(response())
            .mockResolvedValueOnce(response("hound", ["new.go"], 3, "v2"));
        await store.actions.search({ query: "test" });
        await store.actions.loadMore("hound");
        expect(store.getSnapshot().results[0].revision).toBe("v1");
        expect(store.getSnapshot().results[0].files).toHaveLength(1);
        expect(store.getSnapshot().pagination.get("hound")?.error?.code).toBe(
            Code.FailedPrecondition
        );
        search.mockResolvedValueOnce(create(SearchResponseSchema));
        await store.actions.loadMore("hound");
        expect(store.getSnapshot().pagination.get("hound")?.hasMore).toBe(
            false
        );
    });
});

describe("SearchProvider hooks", () => {
    it("shares state, keeps actions stable, and aborts on unmount", async () => {
        const { search, client } = setup();
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                <SearchProvider>{children}</SearchProvider>
            </ClientProvider>
        );
        const { result, unmount } = renderHook(
            () => ({
                all: useSearch(),
                state: useSearchState(),
                actions: useSearchActions(),
            }),
            { wrapper, reactStrictMode: true }
        );
        const actions = result.current.actions;
        expect(search).not.toHaveBeenCalled();
        search.mockResolvedValueOnce(response());
        await act(async () => actions.search({ query: "test" }));
        expect(result.current.all.results).toBe(result.current.state.results);
        expect(result.current.actions).toBe(actions);
        const pending = deferred();
        search.mockReturnValueOnce(pending.promise);
        let task!: Promise<void>;
        act(() => {
            task = actions.loadMore("hound");
        });
        unmount();
        expect(search.mock.calls[1][1]?.signal?.aborted).toBe(true);
        pending.resolve(response());
        await task;
    });

    it("resets state and aborts pending work when the RPC client changes", async () => {
        const first = setup();
        const second = setup();
        let client = first.client;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                <SearchProvider>{children}</SearchProvider>
            </ClientProvider>
        );
        const { result, rerender } = renderHook(useSearch, { wrapper });
        const pending = deferred();
        first.search.mockReturnValue(pending.promise);
        let task!: Promise<void>;
        act(() => {
            task = result.current.search({ query: "old" });
        });
        client = second.client;
        rerender();
        expect(first.search.mock.calls[0][1]?.signal?.aborted).toBe(true);
        expect(result.current.status).toBe("idle");
        pending.resolve(response("old"));
        await act(async () => task);
        expect(result.current.results).toEqual([]);
        second.search.mockResolvedValue(response("new"));
        await act(async () => result.current.search({ query: "new" }));
        expect(result.current.results[0].repo).toBe("new");
    });

    it("action-only consumers do not rerender on search state changes", async () => {
        const { search, client } = setup();
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                <SearchProvider>{children}</SearchProvider>
            </ClientProvider>
        );
        let renders = 0;
        const { result } = renderHook(
            () => {
                renders++;
                return useSearchActions();
            },
            { wrapper }
        );
        search.mockResolvedValue(response());
        await act(async () => result.current.search({ query: "test" }));
        expect(renders).toBe(1);
    });

    it("requires a provider", () => {
        expect(() => renderHook(useSearch)).toThrow("within a SearchProvider");
        expect(() => renderHook(useSearchState)).toThrow(
            "within a SearchProvider"
        );
        expect(() => renderHook(useSearchActions)).toThrow(
            "within a SearchProvider"
        );
    });
});
