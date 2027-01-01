import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
    act,
    cleanup,
    fireEvent,
    render,
    screen,
} from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { createClient, type Client } from "../../client";
import { ClientProvider } from "../../ClientProvider";
import { ConfigProvider } from "../../ConfigProvider";
import {
    GetConfigResponseSchema,
    GetExclusionsResponseSchema,
} from "../../gen/hound_pb";
import { ExcludedFilesPage } from "./ExcludedFilesPage";

const config = create(GetConfigResponseSchema, {
    repos: [
        {
            name: "hound",
            displayName: "Hound source",
            url: "https://host/team/hound.git",
            urlPattern: { baseUrl: "{url}/browse/{path}" },
        },
        {
            name: "docs",
            url: "https://host/team/docs.git",
            urlPattern: { baseUrl: "{url}/files/{path}" },
        },
    ],
});

function deferred<T>() {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>((finish) => {
        resolve = finish;
    });
    return { promise, resolve };
}

function response(filename: string) {
    return create(GetExclusionsResponseSchema, {
        exclusions: [{ filename, reason: "Too large" }],
    });
}

function mount(loadConfig = Promise.resolve(config), homeHref?: string) {
    const getExclusions = vi.fn<Client["getExclusions"]>();
    const client: Client = {
        ...createClient(),
        getConfig: () => loadConfig,
        getExclusions,
    };
    render(
        <StrictMode>
            <ClientProvider client={client}>
                <ConfigProvider>
                    <ExcludedFilesPage homeHref={homeHref} />
                </ConfigProvider>
            </ClientProvider>
        </StrictMode>
    );
    return getExclusions;
}

const repoButton = (name: string) => screen.getByRole("button", { name });
const selectRepo = (name: string) => fireEvent.click(repoButton(name));
const selectionPrompt = "Select a repository to view its excluded files.";
const emptyMessage = "No excluded files in this repository.";
const loadingMessage = "Loading excluded files…";

afterEach(cleanup);

it("waits for configuration and distinguishes no selection, loading, and an empty response", async () => {
    const pendingConfig = deferred<typeof config>();
    const pending = deferred<ReturnType<typeof response>>();
    const getExclusions = mount(pendingConfig.promise).mockReturnValue(
        pending.promise
    );
    expect(screen.queryByRole("group", { name: "Repositories" })).toBeNull();
    expect(
        screen.getByRole("heading", { name: "Excluded files", level: 1 })
    ).toBeTruthy();
    expect(
        screen.getByRole("link", { name: "Home" }).getAttribute("href")
    ).toBe("/");

    await act(async () => pendingConfig.resolve(config));
    expect(repoButton("Hound source").getAttribute("aria-pressed")).toBe(
        "false"
    );
    expect(repoButton("team / docs").getAttribute("aria-pressed")).toBe(
        "false"
    );
    expect(screen.getByText(selectionPrompt)).toBeTruthy();
    expect(screen.queryByText(emptyMessage)).toBeNull();
    expect(getExclusions).not.toHaveBeenCalled();

    selectRepo("Hound source");
    expect(repoButton("Hound source").getAttribute("aria-pressed")).toBe(
        "true"
    );
    expect(getExclusions.mock.calls.map(([request]) => request)).toEqual([
        { repo: "hound" },
    ]);
    expect(
        screen.getByText(loadingMessage).closest('[role="status"]')
    ).toBeTruthy();
    expect(screen.queryByText(selectionPrompt)).toBeNull();
    expect(screen.queryByText(emptyMessage)).toBeNull();

    await act(async () => pending.resolve(create(GetExclusionsResponseSchema)));
    expect(
        screen.getByText(emptyMessage).closest('[role="status"]')
    ).toBeTruthy();
    expect(screen.queryByText(loadingMessage)).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();

    selectRepo("Hound source");
    expect(repoButton("Hound source").getAttribute("aria-pressed")).toBe(
        "true"
    );
    expect(screen.getByText(emptyMessage)).toBeTruthy();
    expect(getExclusions).toHaveBeenCalledTimes(1);
});

it("clears old rows on selection, uses current repository links, and ignores a superseded response", async () => {
    const stale = deferred<ReturnType<typeof response>>();
    const getExclusions = mount()
        .mockResolvedValueOnce(response("before.txt"))
        .mockReturnValueOnce(stale.promise)
        .mockResolvedValueOnce(response("after.txt"))
        .mockResolvedValueOnce(response("guide.md"));
    await screen.findByRole("button", { name: "Hound source" });

    selectRepo("Hound source");
    const firstLink = await screen.findByRole("link", { name: "before.txt" });
    expect(firstLink.getAttribute("href")).toBe(
        "https://host/team/hound/browse/before.txt"
    );
    selectRepo("team / docs");
    expect(repoButton("team / docs").getAttribute("aria-pressed")).toBe("true");
    expect(repoButton("Hound source").getAttribute("aria-pressed")).toBe(
        "false"
    );
    expect(screen.queryByRole("table")).toBeNull();
    expect(screen.getByText(loadingMessage)).toBeTruthy();
    const signal = getExclusions.mock.calls[1][1]?.signal;
    expect(signal?.aborted).toBe(false);

    selectRepo("Hound source");
    expect(signal?.aborted).toBe(true);
    expect(await screen.findByRole("link", { name: "after.txt" })).toBeTruthy();
    await act(async () => stale.resolve(response("stale.md")));
    expect(screen.queryByText("stale.md")).toBeNull();
    expect(screen.getByRole("link", { name: "after.txt" })).toBeTruthy();

    selectRepo("team / docs");
    const docsLink = await screen.findByRole("link", { name: "guide.md" });
    expect(docsLink.getAttribute("href")).toBe(
        "https://host/team/docs/files/guide.md"
    );
    expect(screen.queryByText("after.txt")).toBeNull();
});

it("reports a failure and retries the selected repository", async () => {
    const retry = deferred<ReturnType<typeof response>>();
    const getExclusions = mount(Promise.resolve(config), "/?q=hello")
        .mockRejectedValueOnce(new ConnectError("Offline", Code.Unavailable))
        .mockReturnValueOnce(retry.promise);
    expect(
        screen.getByRole("link", { name: "Home" }).getAttribute("href")
    ).toBe("/?q=hello");
    await screen.findByRole("button", { name: "team / docs" });
    selectRepo("team / docs");
    expect((await screen.findByRole("alert")).textContent).toContain("Offline");
    expect(screen.queryByText(emptyMessage)).toBeNull();

    fireEvent.click(
        screen.getByRole("button", { name: "Retry loading excluded files" })
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText(loadingMessage)).toBeTruthy();
    expect(getExclusions.mock.calls.map(([request]) => request)).toEqual([
        { repo: "docs" },
        { repo: "docs" },
    ]);
    await act(async () => retry.resolve(response("archive.zip")));
    expect(screen.getByRole("table", { name: "Excluded files" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "archive.zip" })).toBeTruthy();
});
