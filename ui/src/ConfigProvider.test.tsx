import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "./client";
import { createClient } from "./client";
import { ClientProvider } from "./ClientProvider";
import { ConfigProvider } from "./ConfigProvider";
import type { GetConfigResponse } from "./gen/hound_pb";
import { GetConfigResponseSchema } from "./gen/hound_pb";
import { useConfig } from "./useConfig";
import { useRepos } from "./useRepos";

afterEach(cleanup);

function deferred() {
    let resolve!: (value: GetConfigResponse) => void;
    let reject!: (error: unknown) => void;
    const promise = new Promise<GetConfigResponse>((res, rej) => {
        resolve = res;
        reject = rej;
    });
    return { promise, resolve, reject };
}

function setup() {
    const getConfig = vi.fn<Client["getConfig"]>();
    const client = { ...createClient(), getConfig };
    const wrapper = ({ children }: { children: ReactNode }) => (
        <ClientProvider client={client}>
            <ConfigProvider>{children}</ConfigProvider>
        </ClientProvider>
    );
    return { getConfig, wrapper };
}

const config = create(GetConfigResponseSchema, {
    title: "Source Search",
    repos: [
        { name: "hound", displayName: "Hound" },
        { name: "other", url: "https://example.com/org/project.git" },
    ],
});

describe("ConfigProvider", () => {
    it("loads shared config, exposes repository lookups, and synchronizes the title", async () => {
        document.title = "Initial";
        const { getConfig, wrapper } = setup();
        const request = deferred();
        getConfig.mockReturnValue(request.promise);
        const { result, unmount } = renderHook(
            () => ({
                config: useConfig(),
                repos: useRepos(),
                another: useConfig(),
            }),
            { wrapper }
        );
        expect(result.current.config.isLoading).toBe(true);
        expect(result.current.config.config).toBeUndefined();
        expect(result.current.repos.repos).toEqual([]);
        expect(document.title).toBe("Initial");
        await act(async () => request.resolve(config));
        expect(result.current.config.config).toBe(config);
        expect(result.current.config.isLoading).toBe(false);
        expect(result.current.another).toBe(result.current.config);
        expect(getConfig).toHaveBeenCalledTimes(1);
        expect(result.current.repos.getRepo("hound")).toBe(config.repos[0]);
        expect(result.current.repos.getRepo("missing")).toBeUndefined();
        expect(result.current.repos.getDisplayName("hound")).toBe("Hound");
        expect(result.current.repos.getDisplayName("other")).toBe(
            "org / project"
        );
        expect(result.current.repos.getDisplayName("missing")).toBe("missing");
        expect(document.title).toBe(config.title);
        unmount();
        expect(document.title).toBe("Initial");
    });

    it("treats an empty repository list as a successful response", async () => {
        const { getConfig, wrapper } = setup();
        getConfig.mockResolvedValue(
            create(GetConfigResponseSchema, { title: "Empty" })
        );
        const { result } = renderHook(useRepos, { wrapper });
        await waitFor(() => expect(result.current.isLoading).toBe(false));
        expect(result.current.error).toBeUndefined();
        expect(result.current.repos).toEqual([]);
    });

    it("exposes RPC errors and retries through refresh", async () => {
        const { getConfig, wrapper } = setup();
        const error = new ConnectError("Unavailable", Code.Unavailable);
        const retry = deferred();
        getConfig
            .mockRejectedValueOnce(error)
            .mockReturnValueOnce(retry.promise);
        const { result } = renderHook(useConfig, { wrapper });
        await waitFor(() => expect(result.current.error).toBe(error));
        expect(result.current.isLoading).toBe(false);
        act(() => result.current.refresh());
        expect(result.current.isLoading).toBe(true);
        expect(result.current.error).toBeUndefined();
        await act(async () => retry.resolve(config));
        expect(result.current.config).toBe(config);
        expect(result.current.isLoading).toBe(false);
    });

    it("retains successful config during refresh and on refresh failure", async () => {
        const { getConfig, wrapper } = setup();
        const request = deferred();
        getConfig
            .mockResolvedValueOnce(config)
            .mockReturnValueOnce(request.promise);
        const { result } = renderHook(useConfig, { wrapper });
        await waitFor(() => expect(result.current.config).toBe(config));
        act(() => result.current.refresh());
        expect(result.current.isLoading).toBe(true);
        expect(result.current.config).toBe(config);
        await act(async () => request.reject(new Error("offline")));
        expect(result.current.isLoading).toBe(false);
        expect(result.current.error?.message).toContain("offline");
        expect(result.current.config).toBe(config);
    });

    it("aborts superseded requests and ignores their responses", async () => {
        const { getConfig, wrapper } = setup();
        const first = deferred();
        getConfig
            .mockReturnValueOnce(first.promise)
            .mockResolvedValueOnce(config);
        const { result, unmount } = renderHook(useConfig, { wrapper });
        const firstSignal = getConfig.mock.calls[0][1]?.signal;
        act(() => result.current.refresh());
        await waitFor(() => expect(result.current.config).toBe(config));
        expect(firstSignal?.aborted).toBe(true);
        await act(async () =>
            first.resolve(create(GetConfigResponseSchema, { title: "Stale" }))
        );
        expect(result.current.config).toBe(config);
        unmount();
        expect(getConfig.mock.calls[1][1]?.signal?.aborted).toBe(true);
    });

    it("discards configuration when the RPC client changes", async () => {
        const first = deferred();
        const second = deferred();
        const firstClient = {
            ...createClient(),
            getConfig: vi.fn().mockReturnValue(first.promise),
        };
        const secondClient = {
            ...createClient(),
            getConfig: vi.fn().mockReturnValue(second.promise),
        };
        let client = firstClient;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                <ConfigProvider>{children}</ConfigProvider>
            </ClientProvider>
        );
        const { result, rerender } = renderHook(useConfig, { wrapper });
        await act(async () => first.resolve(config));
        client = secondClient;
        rerender();
        expect(result.current.config).toBeUndefined();
        expect(result.current.isLoading).toBe(true);
        const replacement = create(GetConfigResponseSchema, {
            title: "Another server",
        });
        await act(async () => second.resolve(replacement));
        expect(result.current.config).toBe(replacement);
        expect(document.title).toBe(replacement.title);
    });

    it("does not restore old config when switching back to a previous client", async () => {
        const refetch = deferred();
        const replacement = deferred();
        const firstClient = {
            ...createClient(),
            getConfig: vi
                .fn<Client["getConfig"]>()
                .mockResolvedValueOnce(config)
                .mockReturnValueOnce(refetch.promise),
        };
        const secondClient = {
            ...createClient(),
            getConfig: vi
                .fn<Client["getConfig"]>()
                .mockReturnValue(replacement.promise),
        };
        let client = firstClient;
        const wrapper = ({ children }: { children: ReactNode }) => (
            <ClientProvider client={client}>
                <ConfigProvider>{children}</ConfigProvider>
            </ClientProvider>
        );
        const { result, rerender } = renderHook(useConfig, { wrapper });
        await waitFor(() => expect(result.current.config).toBe(config));
        client = secondClient;
        rerender();
        client = firstClient;
        rerender();
        expect(result.current.config).toBeUndefined();
        expect(result.current.isLoading).toBe(true);
        expect(secondClient.getConfig.mock.calls[0][1]?.signal?.aborted).toBe(
            true
        );
        await act(async () => replacement.resolve(config));
        expect(result.current.config).toBeUndefined();
        const fresh = create(GetConfigResponseSchema, { title: "Fresh" });
        await act(async () => refetch.resolve(fresh));
        expect(result.current.config).toBe(fresh);
    });

    it("loads successfully under StrictMode effect replay", async () => {
        const { getConfig, wrapper } = setup();
        getConfig.mockResolvedValue(config);
        const { result } = renderHook(useConfig, {
            wrapper,
            reactStrictMode: true,
        });
        await waitFor(() => expect(result.current.config).toBe(config));
        expect(result.current.error).toBeUndefined();
        expect(getConfig.mock.calls[0][1]?.signal?.aborted).toBe(true);
    });

    it("requires a configuration provider for both hooks", () => {
        expect(() => renderHook(useConfig)).toThrow("within a ConfigProvider");
        expect(() => renderHook(useRepos)).toThrow("within a ConfigProvider");
    });
});
