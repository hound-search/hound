import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "./client";
import { createClient } from "./client";
import type { GetExclusionsResponse } from "./gen/hound_pb";
import { GetExclusionsResponseSchema } from "./gen/hound_pb";
import { ClientProvider } from "./ClientProvider";
import { useRepoExclusions } from "./useRepoExclusions";

afterEach(cleanup);

function deferred() {
    let resolve!: (value: GetExclusionsResponse) => void;
    let reject!: (error: unknown) => void;
    const promise = new Promise<GetExclusionsResponse>((res, rej) => {
        resolve = res;
        reject = rej;
    });
    return { promise, resolve, reject };
}

function setup() {
    const getExclusions = vi.fn<Client["getExclusions"]>();
    const client = { ...createClient(), getExclusions };
    const wrapper = ({ children }: { children: ReactNode }) => (
        <ClientProvider client={client}>{children}</ClientProvider>
    );
    return { getExclusions, client, wrapper };
}

const response = create(GetExclusionsResponseSchema, {
    exclusions: [{ filename: "generated.go", reason: "Auto generated" }],
});

describe("useRepoExclusions", () => {
    it("stays idle without a repository and loads on selection", async () => {
        const { getExclusions, wrapper } = setup();
        const pending = deferred();
        getExclusions.mockReturnValue(pending.promise);
        const initialProps: { repo?: string | null } = {};
        const { result, rerender } = renderHook(
            ({ repo }: { repo?: string | null }) => useRepoExclusions(repo),
            {
                wrapper,
                initialProps,
            }
        );
        for (const repo of [undefined, null, ""]) {
            rerender({ repo });
            act(() => result.current.refresh());
            expect(result.current).toMatchObject({
                exclusions: [],
                isLoading: false,
                error: undefined,
            });
        }
        expect(getExclusions).not.toHaveBeenCalled();
        rerender({ repo: "hound" });
        expect(result.current.isLoading).toBe(true);
        expect(getExclusions.mock.calls[0][0]).toEqual({ repo: "hound" });
        await act(async () => pending.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        expect(result.current.isLoading).toBe(false);
    });

    it("returns an empty array before loading and for an empty successful response", async () => {
        const { getExclusions, wrapper } = setup();
        const pending = deferred();
        getExclusions.mockReturnValue(pending.promise);
        const { result } = renderHook(() => useRepoExclusions("hound"), {
            wrapper,
        });
        expect(result.current.exclusions).toEqual([]);
        await act(async () =>
            pending.resolve(create(GetExclusionsResponseSchema))
        );
        expect(result.current.isLoading).toBe(false);
        expect(result.current.exclusions).toEqual([]);
        expect(result.current.error).toBeUndefined();
    });

    it("exposes typed errors and retries through refresh", async () => {
        const { getExclusions, wrapper } = setup();
        const error = new ConnectError("unknown repo", Code.NotFound);
        const initial = deferred();
        const pending = deferred();
        getExclusions
            .mockReturnValueOnce(initial.promise)
            .mockReturnValueOnce(pending.promise);
        const { result } = renderHook(() => useRepoExclusions("hound"), {
            wrapper,
        });
        await act(async () => initial.reject(error));
        expect(result.current.error).toBe(error);
        expect(result.current.isLoading).toBe(false);
        act(() => result.current.refresh());
        expect(result.current.isLoading).toBe(true);
        expect(result.current.error).toBeUndefined();
        await act(async () => pending.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
    });

    it("retains loaded exclusions during refresh and on refresh failure", async () => {
        const { getExclusions, wrapper } = setup();
        const initial = deferred();
        const pending = deferred();
        getExclusions
            .mockReturnValueOnce(initial.promise)
            .mockReturnValueOnce(pending.promise);
        const { result, rerender } = renderHook(
            () => useRepoExclusions("hound"),
            { wrapper }
        );
        await act(async () => initial.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        const refresh = result.current.refresh;
        rerender();
        expect(getExclusions).toHaveBeenCalledTimes(1);
        expect(result.current.refresh).toBe(refresh);
        act(refresh);
        expect(result.current.isLoading).toBe(true);
        expect(result.current.exclusions).toBe(response.exclusions);
        await act(async () => pending.reject(new Error("offline")));
        expect(result.current.error?.message).toContain("offline");
        expect(result.current.exclusions).toBe(response.exclusions);
        expect(result.current.isLoading).toBe(false);
    });

    it("aborts superseded requests and ignores late successes and errors", async () => {
        const { getExclusions, wrapper } = setup();
        const first = deferred();
        const second = deferred();
        const third = deferred();
        getExclusions
            .mockReturnValueOnce(first.promise)
            .mockReturnValueOnce(second.promise)
            .mockReturnValueOnce(third.promise);
        const { result, rerender } = renderHook(
            ({ repo }) => useRepoExclusions(repo),
            {
                wrapper,
                initialProps: { repo: "a" },
            }
        );
        act(() => result.current.refresh());
        rerender({ repo: "b" });
        await act(async () => third.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        await act(async () => {
            first.resolve(create(GetExclusionsResponseSchema));
            second.reject(new Error("stale"));
        });
        expect(getExclusions.mock.calls[0][1]?.signal?.aborted).toBe(true);
        expect(getExclusions.mock.calls[1][1]?.signal?.aborted).toBe(true);
        expect(result.current.exclusions).toBe(response.exclusions);
        expect(result.current.error).toBeUndefined();
    });

    it("clears previous data on repository changes, including when reselecting after disabling", async () => {
        const { getExclusions, wrapper } = setup();
        const initial = deferred();
        const pending = deferred();
        const reselected = deferred();
        getExclusions
            .mockReturnValueOnce(initial.promise)
            .mockReturnValueOnce(pending.promise)
            .mockReturnValueOnce(reselected.promise);
        const { result, rerender } = renderHook(
            ({ repo }) => useRepoExclusions(repo),
            {
                wrapper,
                initialProps: { repo: "a" },
            }
        );
        await act(async () => initial.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        rerender({ repo: "b" });
        expect(result.current.exclusions).toEqual([]);
        expect(result.current.isLoading).toBe(true);
        rerender({ repo: "" });
        expect(result.current.isLoading).toBe(false);
        expect(getExclusions.mock.calls[1][1]?.signal?.aborted).toBe(true);
        expect(getExclusions).toHaveBeenCalledTimes(2);
        rerender({ repo: "a" });
        expect(getExclusions.mock.calls[2][0]).toEqual({ repo: "a" });
        expect(result.current.isLoading).toBe(true);
        expect(result.current.exclusions).toEqual([]);
        await act(async () => pending.resolve(response));
        expect(result.current.exclusions).toEqual([]);
        await act(async () => reselected.resolve(response));
        expect(result.current.isLoading).toBe(false);
        expect(result.current.exclusions).toBe(response.exclusions);
    });

    it("discards data and reloads when the RPC client changes", async () => {
        const first = setup();
        const second = setup();
        let client = first.client;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                {children}
            </ClientProvider>
        );
        const initial = deferred();
        first.getExclusions.mockReturnValue(initial.promise);
        const pending = deferred();
        second.getExclusions.mockReturnValue(pending.promise);
        const { result, rerender } = renderHook(
            () => useRepoExclusions("hound"),
            { wrapper }
        );
        await act(async () => initial.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        client = second.client;
        rerender();
        expect(result.current.exclusions).toEqual([]);
        expect(result.current.isLoading).toBe(true);
        expect(first.getExclusions.mock.calls[0][1]?.signal?.aborted).toBe(
            true
        );
        await act(async () =>
            pending.resolve(create(GetExclusionsResponseSchema))
        );
        expect(result.current.exclusions).toEqual([]);
    });

    it("works under StrictMode and aborts on unmount", async () => {
        const { getExclusions, wrapper } = setup();
        const pending = deferred();
        getExclusions.mockReturnValue(pending.promise);
        const { result, unmount } = renderHook(
            () => useRepoExclusions("hound"),
            {
                wrapper,
                reactStrictMode: true,
            }
        );
        expect(getExclusions.mock.calls[0][1]?.signal?.aborted).toBe(true);
        await act(async () => pending.resolve(response));
        expect(result.current.exclusions).toBe(response.exclusions);
        unmount();
        expect(getExclusions.mock.calls.at(-1)?.[1]?.signal?.aborted).toBe(
            true
        );
    });

    it("requires the RPC client provider", () => {
        expect(() => renderHook(() => useRepoExclusions("hound"))).toThrow(
            "within a ClientProvider"
        );
    });
});
