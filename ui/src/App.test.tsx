import { create } from "@bufbuild/protobuf";
import {
    act,
    cleanup,
    fireEvent,
    render,
    screen,
} from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import App from "./App";
import { ClientProvider } from "./ClientProvider";
import { ConfigProvider } from "./ConfigProvider";
import { SearchProvider } from "./SearchProvider";
import { createClient, type Client } from "./client";
import { GetConfigResponseSchema, SearchResponseSchema } from "./gen/hound_pb";

const config = create(GetConfigResponseSchema, {
    title: "Example code search",
    repos: [{ name: "example", displayName: "Example" }],
});

function mount(path: string, getConfig: Client["getConfig"]) {
    window.history.replaceState(null, "", path);
    const search = vi.fn().mockResolvedValue(create(SearchResponseSchema));
    const getExclusions = vi.fn();
    const client = { ...createClient(), getConfig, search, getExclusions };
    render(
        <StrictMode>
            <ClientProvider client={client}>
                <ConfigProvider>
                    <SearchProvider>
                        <App />
                    </SearchProvider>
                </ConfigProvider>
            </ClientProvider>
        </StrictMode>
    );
    return { search, getExclusions };
}

afterEach(() => {
    cleanup();
    window.history.replaceState(null, "", "/");
});

it("waits for configuration, offers retry, and restores a shared search only once", async () => {
    let rejectConfig!: (reason: Error) => void;
    const pending = new Promise<never>((_, reject) => {
        rejectConfig = reject;
    });
    const getConfig = vi.fn<Client["getConfig"]>(() => pending);
    const { search } = mount("/?q=shared&i=1", getConfig);
    expect(screen.getByText("Loading configuration…")).toBeTruthy();
    expect(search).not.toHaveBeenCalled();

    await act(async () => rejectConfig(new Error("Server unavailable")));
    expect(screen.getByRole("alert").textContent).toContain(
        "Server unavailable"
    );
    expect(search).not.toHaveBeenCalled();

    getConfig.mockResolvedValue(config);
    await act(async () => {
        fireEvent.click(
            screen.getByRole("button", { name: "Retry loading configuration" })
        );
    });
    const query = screen.getByRole<HTMLInputElement>("searchbox");
    expect(query.value).toBe("shared");
    expect(document.activeElement).toBe(query);
    expect(document.title).toBe(config.title);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
        screen
            .getByRole("link", { name: "Excluded files" })
            .getAttribute("href")
    ).toBe("/excluded_files.html");
    expect(search).toHaveBeenCalledTimes(1);
    expect(search.mock.calls[0][0]).toMatchObject({
        query: "shared",
        ignoreCase: true,
    });
});

it("mounts the exclusions page on direct entry without executing a search", async () => {
    const { search, getExclusions } = mount(
        "/excluded_files.html?q=ignored",
        async () => config
    );
    expect(await screen.findByRole("button", { name: "Example" })).toBeTruthy();
    expect(
        screen.getByRole("heading", { name: "Excluded files" })
    ).toBeTruthy();
    expect(
        screen.getByRole("link", { name: "Home" }).getAttribute("href")
    ).toBe("/");
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(search).not.toHaveBeenCalled();
    expect(getExclusions).not.toHaveBeenCalled();
});

it.each([
    ["/?q=shared", "Excluded files", "/excluded_files.html"],
    ["/excluded_files.html", "Home", "/"],
])(
    "keeps navigation available with no repositories at %s",
    async (path, label, href) => {
        const { search, getExclusions } = mount(path, async () =>
            create(GetConfigResponseSchema)
        );
        expect(
            await screen.findByText("No repositories are configured.")
        ).toBeTruthy();
        expect(
            screen.getByRole("link", { name: label }).getAttribute("href")
        ).toBe(href);
        expect(screen.queryByRole("searchbox")).toBeNull();
        expect(
            screen.queryByRole("group", { name: "Repositories" })
        ).toBeNull();
        expect(search).not.toHaveBeenCalled();
        expect(getExclusions).not.toHaveBeenCalled();
    }
);
