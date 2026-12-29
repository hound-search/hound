import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { createClient, type Client } from "../../client";
import { ClientProvider } from "../../ClientProvider";
import { ConfigProvider } from "../../ConfigProvider";
import {
    GetConfigResponseSchema,
    SearchResponseSchema,
    type GetConfigResponse,
    type SearchResponse,
} from "../../gen/hound_pb";
import { SearchProvider } from "../../SearchProvider";
import { SearchPage } from "./SearchPage";

const config = create(GetConfigResponseSchema, {
    repos: [{ name: "hound", displayName: "Hound" }, { name: "other" }],
});
const query = () =>
    screen.getByRole<HTMLInputElement>("searchbox", { name: "Search query" });
const searchButton = () =>
    screen.getByRole<HTMLButtonElement>("button", { name: "Search" });
const response = (filename: string) =>
    create(SearchResponseSchema, {
        results: [
            {
                repo: "hound",
                revision: "v1",
                filesWithMatch: 2,
                files: [
                    {
                        filename,
                        matches: [{ lineNumber: 1, line: "CAT. DOG" }],
                    },
                ],
            },
        ],
        stats: { filesOpened: 42n, duration: { nanos: 2_500_000 } },
    });

function mount(url: string) {
    let resolveConfig!: (value: GetConfigResponse) => void;
    const pendingConfig = new Promise<GetConfigResponse>((resolve) => {
        resolveConfig = resolve;
    });
    window.history.replaceState(null, "", url);
    const pushState = vi.spyOn(window.history, "pushState");
    const replaceState = vi.spyOn(window.history, "replaceState");
    const search = vi
        .fn<Client["search"]>()
        .mockResolvedValue(create(SearchResponseSchema));
    const client = {
        ...createClient(),
        getConfig: vi.fn(() => pendingConfig),
        search,
    };
    const page = (client: Client) => (
        <StrictMode>
            <ClientProvider client={client}>
                <ConfigProvider>
                    <SearchProvider>
                        <SearchPage />
                    </SearchProvider>
                </ConfigProvider>
            </ClientProvider>
        </StrictMode>
    );
    const view = render(page(client));
    return {
        ...view,
        search,
        pushState,
        replaceState,
        loadConfig: () => act(async () => resolveConfig(config)),
        replaceClient: (client: Client) => view.rerender(page(client)),
    };
}

async function clickAndFlush(button: HTMLElement) {
    await act(async () => {
        fireEvent.click(button);
    });
}

async function traverseHistory(direction: "back" | "forward") {
    await act(async () => {
        // Wait for jsdom to traverse history, then let act flush the restoration.
        await new Promise<void>((resolve) => {
            window.addEventListener("popstate", () => resolve(), { once: true });
            window.history[direction]();
        });
    });
}

afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.history.replaceState(null, "", "/");
});

it("waits for config, runs a legacy URL once in StrictMode, and pages using the submitted options", async () => {
    const { search, pushState, replaceState, container, loadConfig } = mount(
        "/?q=cat.&i=FoShO&literal=true&files=%5Esrc&excludeFiles=test&repos=hound,unknown"
    );
    search
        .mockResolvedValueOnce(response("first.go"))
        .mockResolvedValueOnce(response("second.go"));
    expect(query().value).toBe("cat.");
    expect(searchButton().disabled).toBe(true);
    expect(search).not.toHaveBeenCalled();

    await loadConfig();
    expect(screen.getByText("first.go")).toBeTruthy();
    expect(search).toHaveBeenCalledTimes(1);
    expect(search.mock.calls[0][0]).toMatchObject({
        query: "cat.",
        ignoreCase: true,
        literalSearch: true,
        fileRegexp: "^src",
        excludeFileRegexp: "test",
        repos: ["hound"],
        fileOffset: 0,
        includeStats: true,
    });
    // Verify the page wires server statistics and the default exclusions URL.
    expect(
        screen.getByText("Server time").nextElementSibling?.textContent
    ).toBe("2.5 ms");
    expect(
        screen.getByText("Files opened").nextElementSibling?.textContent
    ).toBe("42");
    expect(
        screen
            .getByRole("link", { name: "Excluded files" })
            .getAttribute("href")
    ).toBe("/excluded_files.html");

    fireEvent.change(query(), { target: { value: "DOG" } });
    expect(search).toHaveBeenCalledTimes(1);
    expect(container.querySelector("mark")?.textContent).toBe("CAT.");
    await clickAndFlush(screen.getByRole("button", { name: "Load more files" }));
    expect(screen.getByText("second.go")).toBeTruthy();
    expect(search.mock.calls[1][0]).toMatchObject({
        query: "cat.",
        repos: ["hound"],
        fileOffset: 1,
        includeStats: false,
    });
    expect(query().value).toBe("DOG");
    expect(pushState).not.toHaveBeenCalled();
    expect(replaceState).not.toHaveBeenCalled();
});

it("pushes only on explicit submission and restores both form and search on Back and Forward", async () => {
    const { search, pushState, replaceState, loadConfig } = mount("/#anchor");
    await loadConfig();
    expect(search).not.toHaveBeenCalled();

    fireEvent.change(query(), { target: { value: "  first query  " } });
    await clickAndFlush(searchButton());
    expect(screen.getByText("No results found.")).toBeTruthy();
    expect(window.location.search).toBe("?q=first+query");
    expect(window.location.hash).toBe("#anchor");

    fireEvent.change(query(), { target: { value: "second + query" } });
    await clickAndFlush(searchButton());
    expect(search).toHaveBeenCalledTimes(2);
    expect(window.location.search).toBe("?q=second+%2B+query");

    fireEvent.change(query(), { target: { value: "unsaved" } });
    await traverseHistory("back");
    expect(query().value).toBe("first query");
    expect(search.mock.calls[2]?.[0].query).toBe("first query");
    await traverseHistory("forward");
    expect(query().value).toBe("second + query");
    expect(search.mock.calls[3]?.[0].query).toBe("second + query");

    expect(pushState).toHaveBeenCalledTimes(2);
    expect(replaceState).not.toHaveBeenCalled();
    await traverseHistory("back");
    expect(search).toHaveBeenCalledTimes(5);
    await traverseHistory("back");
    expect(
        screen.getByText("Enter a query to search your repositories.")
    ).toBeTruthy();
    expect(query().value).toBe("");
    expect(search).toHaveBeenCalledTimes(5);
});

it("preserves whitespace in shared patterns until the form is explicitly submitted", async () => {
    const { search, pushState, replaceState, loadConfig } = mount(
        "/?q=%20foo&literal=1&files=+src&excludeFiles=test%20"
    );
    const sharedPatterns = {
        query: " foo",
        fileRegexp: " src",
        excludeFileRegexp: "test ",
        literalSearch: true,
    };
    await loadConfig();
    expect(search.mock.calls[0]?.[0]).toMatchObject(sharedPatterns);
    expect(query().value).toBe(" foo");
    expect(pushState).not.toHaveBeenCalled();

    await clickAndFlush(searchButton());
    expect(search.mock.calls[1]?.[0]).toMatchObject({
        query: "foo",
        fileRegexp: "src",
        excludeFileRegexp: "test",
        literalSearch: true,
    });
    expect(window.location.search).toBe(
        "?q=foo&literal=1&files=src&excludeFiles=test"
    );

    await traverseHistory("back");
    expect(search.mock.calls[2]?.[0]).toMatchObject(sharedPatterns);
    expect(query().value).toBe(" foo");
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(replaceState).not.toHaveBeenCalled();
});

it("shows no results for a removed repository filter without searching all repositories", async () => {
    const { search, pushState, replaceState, loadConfig } = mount(
        "/?q=foo&repos=deleted-repo"
    );
    search.mockResolvedValueOnce(response("all-repos.go"));
    await loadConfig();
    expect(screen.getByText("No results found.")).toBeTruthy();
    expect(query().value).toBe("foo");
    expect(search).not.toHaveBeenCalled();
    expect(window.location.search).toBe("?q=foo&repos=deleted-repo");

    // The form has no available repository selected, so explicit submission
    // uses its normal all-repositories behavior.
    await clickAndFlush(searchButton());
    expect(screen.getByText("all-repos.go")).toBeTruthy();
    expect(search.mock.calls[0]?.[0]).toMatchObject({
        query: "foo",
        repos: [],
    });
    expect(window.location.search).toBe("?q=foo");

    await traverseHistory("back");
    expect(screen.getByText("No results found.")).toBeTruthy();
    expect(screen.queryByText("all-repos.go")).toBeNull();
    expect(search).toHaveBeenCalledTimes(1);
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(replaceState).not.toHaveBeenCalled();
});

it("cancels a pending search when Back restores an empty URL and reruns it on Forward", async () => {
    const { search, pushState, loadConfig } = mount("/");
    let resolveSearch!: (value: SearchResponse) => void;
    const pendingSearch = new Promise<SearchResponse>((resolve) => {
        resolveSearch = resolve;
    });
    search
        .mockReturnValueOnce(pendingSearch)
        .mockResolvedValueOnce(response("restored.go"));
    await loadConfig();
    fireEvent.change(query(), { target: { value: "cat" } });
    fireEvent.click(searchButton());
    expect(search).toHaveBeenCalledTimes(1);
    const signal = search.mock.calls[0][1]?.signal;
    expect(signal?.aborted).toBe(false);

    await traverseHistory("back");
    expect(
        screen.getByText("Enter a query to search your repositories.")
    ).toBeTruthy();
    expect(query().value).toBe("");
    expect(signal?.aborted).toBe(true);
    expect(search).toHaveBeenCalledTimes(1);

    await traverseHistory("forward");
    expect(screen.getByText("restored.go")).toBeTruthy();
    expect(query().value).toBe("cat");
    expect(search).toHaveBeenCalledTimes(2);
    await act(async () => resolveSearch(response("stale.go")));
    expect(screen.queryByText("stale.go")).toBeNull();
    expect(screen.getByText("restored.go")).toBeTruthy();
    expect(pushState).toHaveBeenCalledTimes(1);
});

it("retries the submitted snapshot without a history entry, and clears on an explicit blank submission", async () => {
    const { search, pushState, loadConfig } = mount("/?q=original&repos=hound");
    search
        .mockRejectedValueOnce(
            new ConnectError("Unavailable", Code.Unavailable)
        )
        .mockResolvedValueOnce(response("retry.go"));
    await loadConfig();
    expect(screen.getByRole("alert").textContent).toContain("Unavailable");
    fireEvent.change(query(), { target: { value: "unsaved edit" } });
    await clickAndFlush(screen.getByRole("button", { name: "Retry search" }));
    expect(screen.getByText("retry.go")).toBeTruthy();
    expect(search.mock.calls[1][0]).toMatchObject({
        query: "original",
        repos: ["hound"],
        fileOffset: 0,
    });
    expect(query().value).toBe("unsaved edit");
    expect(pushState).not.toHaveBeenCalled();

    fireEvent.change(query(), { target: { value: "   " } });
    fireEvent.click(searchButton());
    expect(
        screen.getByText("Enter a query to search your repositories.")
    ).toBeTruthy();
    expect(search).toHaveBeenCalledTimes(2);
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(new URLSearchParams(window.location.search).has("q")).toBe(false);
});

it("replays the current URL after client replacement without replacing unsaved form edits", async () => {
    const { search, pushState, replaceState, loadConfig, replaceClient } = mount(
        "/?q=initial&repos=hound"
    );
    search.mockResolvedValue(response("old-client.go"));
    await loadConfig();
    expect(screen.getByText("old-client.go")).toBeTruthy();
    fireEvent.change(query(), { target: { value: "submitted" } });
    await clickAndFlush(searchButton());
    expect(search).toHaveBeenCalledTimes(2);
    expect(window.location.search).toBe("?q=submitted&repos=hound");
    fireEvent.change(query(), { target: { value: "unsaved edit" } });

    let resolveConfig!: (value: GetConfigResponse) => void;
    const pendingConfig = new Promise<GetConfigResponse>((resolve) => {
        resolveConfig = resolve;
    });
    const replacementSearch = vi
        .fn<Client["search"]>()
        .mockResolvedValue(response("new-client.go"));
    replaceClient({
        ...createClient(),
        getConfig: () => pendingConfig,
        search: replacementSearch,
    });
    expect(searchButton().disabled).toBe(true);
    expect(screen.queryByText("old-client.go")).toBeNull();
    expect(replacementSearch).not.toHaveBeenCalled();

    // Hound is now the only repository, so its explicit URL filter means all.
    await act(async () =>
        resolveConfig(
            create(GetConfigResponseSchema, { repos: [config.repos[0]] })
        )
    );
    expect(screen.getByText("new-client.go")).toBeTruthy();
    expect(replacementSearch).toHaveBeenCalledTimes(1);
    expect(replacementSearch.mock.calls[0][0]).toMatchObject({
        query: "submitted",
        repos: [],
    });
    expect(query().value).toBe("unsaved edit");
    expect(window.location.search).toBe("?q=submitted&repos=hound");
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(replaceState).not.toHaveBeenCalled();
});
