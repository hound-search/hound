import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
    act,
    cleanup,
    fireEvent,
    render,
    screen,
    waitFor,
} from "@testing-library/react";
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

function mount(
    url: string,
    loadConfig: Promise<GetConfigResponse> = Promise.resolve(config)
) {
    window.history.replaceState(null, "", url);
    const pushState = vi.spyOn(window.history, "pushState");
    const replaceState = vi.spyOn(window.history, "replaceState");
    const search = vi
        .fn<Client["search"]>()
        .mockResolvedValue(create(SearchResponseSchema));
    const client = {
        ...createClient(),
        getConfig: vi.fn(() => loadConfig),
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
        replaceClient: (client: Client) => view.rerender(page(client)),
    };
}

afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.history.replaceState(null, "", "/");
});

it("waits for config, runs a legacy URL once in StrictMode, and pages using the submitted options", async () => {
    let resolveConfig!: (value: GetConfigResponse) => void;
    const pendingConfig = new Promise<GetConfigResponse>((resolve) => {
        resolveConfig = resolve;
    });
    const { search, pushState, replaceState, container } = mount(
        "/?q=cat.&i=FoShO&literal=true&files=%5Esrc&excludeFiles=test&repos=hound,unknown",
        pendingConfig
    );
    search
        .mockResolvedValueOnce(response("first.go"))
        .mockResolvedValueOnce(response("second.go"));
    expect(query().value).toBe("cat.");
    expect(searchButton().disabled).toBe(true);
    expect(search).not.toHaveBeenCalled();

    await act(async () => resolveConfig(config));
    expect(await screen.findByText("first.go")).toBeTruthy();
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
    expect(
        screen
            .getByRole("button", { name: "Advanced search" })
            .getAttribute("aria-expanded")
    ).toBe("true");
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
    expect(container.querySelector("mark")?.textContent).toBe("CAT.");

    fireEvent.change(query(), { target: { value: "DOG" } });
    expect(search).toHaveBeenCalledTimes(1);
    expect(container.querySelector("mark")?.textContent).toBe("CAT.");
    fireEvent.click(screen.getByRole("button", { name: "Load more files" }));
    expect(await screen.findByText("second.go")).toBeTruthy();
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
    const { search, pushState, replaceState } = mount("/#anchor");
    await waitFor(() => expect(searchButton().disabled).toBe(false));
    expect(search).not.toHaveBeenCalled();

    fireEvent.change(query(), { target: { value: "  first query  " } });
    fireEvent.click(searchButton());
    expect(await screen.findByText("No results found.")).toBeTruthy();
    expect(query().value).toBe("  first query  ");
    expect(window.location.search).toBe("?q=first+query");
    expect(window.location.hash).toBe("#anchor");

    fireEvent.change(query(), { target: { value: "second + query" } });
    fireEvent.click(searchButton());
    await waitFor(() => expect(search).toHaveBeenCalledTimes(2));
    expect(window.location.search).toBe("?q=second+%2B+query");

    fireEvent.change(query(), { target: { value: "unsaved" } });
    window.history.back();
    await waitFor(() => expect(query().value).toBe("first query"));
    await waitFor(() =>
        expect(search.mock.calls[2]?.[0].query).toBe("first query")
    );
    window.history.forward();
    await waitFor(() => expect(query().value).toBe("second + query"));
    await waitFor(() =>
        expect(search.mock.calls[3]?.[0].query).toBe("second + query")
    );

    expect(pushState).toHaveBeenCalledTimes(2);
    expect(replaceState).not.toHaveBeenCalled();
    window.history.back();
    await waitFor(() => expect(search).toHaveBeenCalledTimes(5));
    window.history.back();
    expect(
        await screen.findByText("Enter a query to search your repositories.")
    ).toBeTruthy();
    expect(query().value).toBe("");
    expect(search).toHaveBeenCalledTimes(5);
});

it("preserves whitespace in shared patterns until the form is explicitly submitted", async () => {
    const { search, pushState, replaceState } = mount(
        "/?q=%20foo&literal=1&files=+src&excludeFiles=test%20"
    );
    const sharedPatterns = {
        query: " foo",
        fileRegexp: " src",
        excludeFileRegexp: "test ",
        literalSearch: true,
    };
    await waitFor(() =>
        expect(search.mock.calls[0]?.[0]).toMatchObject(sharedPatterns)
    );
    expect(query().value).toBe(" foo");
    expect(pushState).not.toHaveBeenCalled();

    fireEvent.click(searchButton());
    expect(search.mock.calls[1]?.[0]).toMatchObject({
        query: "foo",
        fileRegexp: "src",
        excludeFileRegexp: "test",
        literalSearch: true,
    });
    expect(window.location.search).toBe(
        "?q=foo&literal=1&files=src&excludeFiles=test"
    );

    window.history.back();
    await waitFor(() =>
        expect(search.mock.calls[2]?.[0]).toMatchObject(sharedPatterns)
    );
    expect(query().value).toBe(" foo");
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(replaceState).not.toHaveBeenCalled();
});

it("shows no results for a removed repository filter without searching all repositories", async () => {
    const { search, pushState, replaceState } = mount(
        "/?q=foo&repos=deleted-repo"
    );
    search.mockResolvedValueOnce(response("all-repos.go"));
    expect(await screen.findByText("No results found.")).toBeTruthy();
    expect(query().value).toBe("foo");
    expect(search).not.toHaveBeenCalled();
    expect(window.location.search).toBe("?q=foo&repos=deleted-repo");

    // The form has no available repository selected, so explicit submission
    // uses its normal all-repositories behavior.
    fireEvent.click(searchButton());
    expect(await screen.findByText("all-repos.go")).toBeTruthy();
    expect(search.mock.calls[0]?.[0]).toMatchObject({
        query: "foo",
        repos: [],
    });
    expect(window.location.search).toBe("?q=foo");

    window.history.back();
    expect(await screen.findByText("No results found.")).toBeTruthy();
    expect(screen.queryByText("all-repos.go")).toBeNull();
    expect(search).toHaveBeenCalledTimes(1);
    expect(pushState).toHaveBeenCalledTimes(1);
    expect(replaceState).not.toHaveBeenCalled();
});

it("cancels a pending search when Back restores an empty URL and reruns it on Forward", async () => {
    const { search, pushState } = mount("/");
    let resolveSearch!: (value: SearchResponse) => void;
    const pendingSearch = new Promise<SearchResponse>((resolve) => {
        resolveSearch = resolve;
    });
    search
        .mockReturnValueOnce(pendingSearch)
        .mockResolvedValueOnce(response("restored.go"));
    await waitFor(() => expect(searchButton().disabled).toBe(false));
    fireEvent.change(query(), { target: { value: "cat" } });
    fireEvent.click(searchButton());
    expect(search).toHaveBeenCalledTimes(1);
    const signal = search.mock.calls[0][1]?.signal;
    expect(signal?.aborted).toBe(false);

    window.history.back();
    expect(
        await screen.findByText("Enter a query to search your repositories.")
    ).toBeTruthy();
    expect(query().value).toBe("");
    expect(signal?.aborted).toBe(true);
    expect(search).toHaveBeenCalledTimes(1);

    window.history.forward();
    expect(await screen.findByText("restored.go")).toBeTruthy();
    expect(query().value).toBe("cat");
    expect(search).toHaveBeenCalledTimes(2);
    await act(async () => resolveSearch(response("stale.go")));
    expect(screen.queryByText("stale.go")).toBeNull();
    expect(screen.getByText("restored.go")).toBeTruthy();
    expect(pushState).toHaveBeenCalledTimes(1);
});

it("retries the submitted snapshot without a history entry, and clears on an explicit blank submission", async () => {
    const { search, pushState } = mount("/?q=original&repos=hound");
    search
        .mockRejectedValueOnce(
            new ConnectError("Unavailable", Code.Unavailable)
        )
        .mockResolvedValueOnce(response("retry.go"));
    expect((await screen.findByRole("alert")).textContent).toContain(
        "Unavailable"
    );
    fireEvent.change(query(), { target: { value: "unsaved edit" } });
    fireEvent.click(screen.getByRole("button", { name: "Retry search" }));
    expect(await screen.findByText("retry.go")).toBeTruthy();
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
    const { search, pushState, replaceState, replaceClient } = mount(
        "/?q=initial&repos=hound"
    );
    search.mockResolvedValue(response("old-client.go"));
    expect(await screen.findByText("old-client.go")).toBeTruthy();
    fireEvent.change(query(), { target: { value: "submitted" } });
    fireEvent.click(searchButton());
    await waitFor(() => expect(search).toHaveBeenCalledTimes(2));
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
    expect(await screen.findByText("new-client.go")).toBeTruthy();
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
