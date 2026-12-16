import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { HoundClient } from "./client";
import { createHoundClient } from "./client";
import type { UpdateResponse } from "./gen/hound_pb";
import { UpdateResponseSchema } from "./gen/hound_pb";
import { HoundClientProvider } from "./HoundClientProvider";
import { useRepoUpdate } from "./useRepoUpdate";

afterEach(cleanup);

function deferred() {
    let resolve!: (value: UpdateResponse) => void;
    let reject!: (error: unknown) => void;
    const promise = new Promise<UpdateResponse>((res, rej) => {
        resolve = res;
        reject = rej;
    });
    return { promise, resolve, reject };
}

function setup() {
    const update = vi.fn<HoundClient["update"]>();
    const client = { ...createHoundClient(), update };
    const wrapper = ({ children }: { children: ReactNode }) => (
        <HoundClientProvider client={client}>{children}</HoundClientProvider>
    );
    return { update, client, wrapper };
}

const response = create(UpdateResponseSchema, {
    updated: { accepted: true, declined: false },
});

describe("useRepoUpdate", () => {
    it("stays idle on mount and rerender, including StrictMode", () => {
        const { update, wrapper } = setup();
        const { result, rerender } = renderHook(useRepoUpdate, {
            wrapper,
            reactStrictMode: true,
        });
        expect(result.current).toMatchObject({
            isPending: false,
            error: undefined,
            updated: undefined,
        });
        const action = result.current.update;
        rerender();
        expect(result.current.update).toBe(action);
        expect(update).not.toHaveBeenCalled();
    });

    it("submits a deduplicated snapshot and exposes both accepted and declined repositories", async () => {
        const { update, wrapper } = setup();
        const pending = deferred();
        update.mockReturnValue(pending.promise);
        const { result } = renderHook(useRepoUpdate, { wrapper });
        const repos = ["accepted", "declined", "accepted"];
        let task!: Promise<void>;
        act(() => {
            task = result.current.update(repos);
        });
        repos.push("later");
        expect(update.mock.calls[0][0]).toEqual({
            repos: ["accepted", "declined"],
        });
        expect(result.current.isPending).toBe(true);
        expect(result.current.updated).toBeUndefined();
        await act(async () => {
            pending.resolve(response);
            await task;
        });
        expect(result.current.updated).toEqual({
            accepted: true,
            declined: false,
        });
        expect(result.current.error).toBeUndefined();
        expect(result.current.isPending).toBe(false);
    });

    it("supports explicit all-repository updates and an empty successful response", async () => {
        const { update, wrapper } = setup();
        update.mockResolvedValue(create(UpdateResponseSchema));
        const { result } = renderHook(useRepoUpdate, { wrapper });
        await act(async () => result.current.update());
        await act(async () => result.current.update([]));
        expect(update.mock.calls.map((call) => call[0])).toEqual([
            { repos: [] },
            { repos: [] },
        ]);
        expect(result.current.updated).toEqual({});
        expect(result.current.isPending).toBe(false);
        expect(result.current.error).toBeUndefined();
    });

    it("ignores overlapping calls, including calls before React rerenders", async () => {
        const { update, wrapper } = setup();
        const pending = deferred();
        update.mockReturnValue(pending.promise);
        const { result } = renderHook(useRepoUpdate, { wrapper });
        let task!: Promise<void>;
        act(() => {
            task = result.current.update(["accepted"]);
            void result.current.update(["accepted"]);
            void result.current.update(["other"]);
        });
        expect(update).toHaveBeenCalledTimes(1);
        await act(async () => {
            pending.resolve(response);
            await task;
        });
        await act(async () => result.current.update(["other"]));
        expect(update).toHaveBeenCalledTimes(2);
    });

    it("exposes typed errors and clears them on an explicit retry", async () => {
        const { update, wrapper } = setup();
        const error = new ConnectError("unknown repository", Code.NotFound);
        const pending = deferred();
        update
            .mockRejectedValueOnce(error)
            .mockReturnValueOnce(pending.promise);
        const { result } = renderHook(useRepoUpdate, { wrapper });
        await act(async () => result.current.update(["unknown"]));
        expect(result.current).toMatchObject({
            error,
            isPending: false,
            updated: undefined,
        });
        let task!: Promise<void>;
        act(() => {
            task = result.current.update(["accepted"]);
        });
        expect(result.current.error).toBeUndefined();
        expect(result.current.isPending).toBe(true);
        await act(async () => {
            pending.resolve(response);
            await task;
        });
        expect(result.current.updated).toBe(response.updated);
    });

    it("clears old acceptance results for a new request and normalizes unknown errors", async () => {
        const { update, wrapper } = setup();
        const pending = deferred();
        update
            .mockResolvedValueOnce(response)
            .mockReturnValueOnce(pending.promise);
        const { result } = renderHook(useRepoUpdate, { wrapper });
        await act(async () => result.current.update(["accepted"]));
        let task!: Promise<void>;
        act(() => {
            task = result.current.update(["other"]);
        });
        expect(result.current.updated).toBeUndefined();
        await act(async () => {
            pending.reject(new Error("offline"));
            await task;
        });
        expect(result.current.error?.message).toContain("offline");
        expect(result.current.updated).toBeUndefined();
        expect(result.current.isPending).toBe(false);
    });

    it("aborts on client replacement and ignores late responses and errors", async () => {
        const first = setup();
        const second = setup();
        let client = first.client;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <HoundClientProvider client={client}>
                {children}
            </HoundClientProvider>
        );
        const stale = deferred();
        const fresh = deferred();
        first.update.mockReturnValue(stale.promise);
        second.update.mockReturnValue(fresh.promise);
        const { result, rerender } = renderHook(useRepoUpdate, { wrapper });
        let oldTask!: Promise<void>;
        act(() => {
            oldTask = result.current.update(["old"]);
        });
        client = second.client;
        rerender();
        expect(first.update.mock.calls[0][1]?.signal?.aborted).toBe(true);
        expect(result.current).toMatchObject({
            isPending: false,
            error: undefined,
            updated: undefined,
        });
        let newTask!: Promise<void>;
        act(() => {
            newTask = result.current.update(["new"]);
        });
        await act(async () => {
            stale.reject(new Error("stale"));
            await oldTask;
        });
        expect(result.current.isPending).toBe(true);
        expect(result.current.error).toBeUndefined();
        await act(async () => {
            fresh.resolve(response);
            await newTask;
        });
        expect(result.current.updated).toBe(response.updated);
    });

    it("does not restore previous acceptance results when switching back to a client", async () => {
        const first = setup();
        const second = setup();
        let client = first.client;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <HoundClientProvider client={client}>
                {children}
            </HoundClientProvider>
        );
        first.update.mockResolvedValue(response);
        const { result, rerender } = renderHook(useRepoUpdate, { wrapper });
        await act(async () => result.current.update(["accepted"]));
        expect(result.current.updated).toBe(response.updated);
        client = second.client;
        rerender();
        expect(result.current.updated).toBeUndefined();
        client = first.client;
        rerender();
        expect(result.current).toMatchObject({
            isPending: false,
            error: undefined,
            updated: undefined,
        });
        expect(first.update).toHaveBeenCalledTimes(1);
        expect(second.update).not.toHaveBeenCalled();
    });

    it("aborts on unmount and ignores late completion", async () => {
        const { update, wrapper } = setup();
        const pending = deferred();
        update.mockReturnValue(pending.promise);
        const { result, unmount } = renderHook(useRepoUpdate, { wrapper });
        let task!: Promise<void>;
        act(() => {
            task = result.current.update(["accepted"]);
        });
        unmount();
        expect(update.mock.calls[0][1]?.signal?.aborted).toBe(true);
        pending.resolve(response);
        await task;
    });

    it("requires the RPC client provider", () => {
        expect(() => renderHook(useRepoUpdate)).toThrow(
            "within a HoundClientProvider"
        );
    });
});
