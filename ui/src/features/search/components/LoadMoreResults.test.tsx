import { Code, ConnectError } from "@connectrpc/connect";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { RepoPagination } from "../../../searchStore";
import { LoadMoreResults } from "./LoadMoreResults";

afterEach(cleanup);

const ready: RepoPagination = {
    hasMore: true,
    isLoading: false,
    error: undefined,
};

it("reports matching file counts and disables the load action while a page is pending", () => {
    const onLoadMore = vi.fn();
    const props = {
        repositoryName: "Example",
        loadedFiles: 20,
        availableFiles: 45,
        onLoadMore,
    };
    const { rerender } = render(
        <LoadMoreResults {...props} pagination={ready} />
    );
    const status = screen.getByRole("status");
    expect(status.textContent).toBe("Showing 20 of 45 matching files.");
    const button = screen.getByRole<HTMLButtonElement>("button", {
        name: "Load all 45 matches in Example",
    });
    expect(button.type).toBe("button");
    expect(button.disabled).toBe(false);
    fireEvent.click(button);
    expect(onLoadMore).toHaveBeenCalledTimes(1);

    rerender(
        <LoadMoreResults
            {...props}
            pagination={{ ...ready, isLoading: true }}
        />
    );
    expect(status.textContent).toBe(
        "Showing 20 of 45 matching files. Loading more files…"
    );
    expect(button.disabled).toBe(true);
    fireEvent.click(button);
    expect(onLoadMore).toHaveBeenCalledTimes(1);

    rerender(
        <LoadMoreResults {...props} loadedFiles={40} pagination={ready} />
    );
    expect(status.textContent).toBe("Showing 40 of 45 matching files.");
    expect(button.disabled).toBe(false);
});

it("keeps the counts on failure, renders a local alert as text, and retries through the same callback", () => {
    const onLoadMore = vi.fn();
    const props = {
        repositoryName: "Example",
        loadedFiles: 20,
        availableFiles: 21,
        onLoadMore,
    };
    const error = new ConnectError("Try again <img src=x>", Code.Unavailable);
    const { rerender } = render(
        <LoadMoreResults {...props} pagination={{ ...ready, error }} />
    );
    expect(screen.getByRole("status").textContent).toBe(
        "Showing 20 of 21 matching files."
    );
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toBe(
        "Could not load more files. Try again <img src=x>"
    );
    expect(alert.querySelector("img")).toBeNull();
    fireEvent.click(
        screen.getByRole("button", { name: "Retry loading files" })
    );
    expect(onLoadMore).toHaveBeenCalledTimes(1);

    rerender(
        <LoadMoreResults
            {...props}
            pagination={{ ...ready, isLoading: true }}
        />
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>("button").disabled).toBe(true);
});

it("does not promise to load every match when more than one batch remains", () => {
    render(
        <LoadMoreResults
            repositoryName="Example"
            loadedFiles={20}
            availableFiles={2021}
            pagination={ready}
            onLoadMore={vi.fn()}
        />
    );
    expect(
        screen.getByRole("button", { name: "Load more matches in Example" })
    ).toBeTruthy();
});

it("keeps the count without an action when pagination is absent or exhausted", () => {
    const props = {
        repositoryName: "Example",
        loadedFiles: 20,
        availableFiles: 45,
        onLoadMore: vi.fn(),
    };
    const { rerender } = render(<LoadMoreResults {...props} />);
    expect(screen.getByRole("status").textContent).toBe(
        "Showing 20 of 45 matching files."
    );
    expect(screen.queryByRole("button")).toBeNull();

    // An empty page can exhaust pagination before the reported count is reached.
    rerender(
        <LoadMoreResults {...props} pagination={{ ...ready, hasMore: false }} />
    );
    expect(screen.getByRole("status").textContent).toBe(
        "Showing 20 of 45 matching files."
    );
    expect(screen.queryByRole("button")).toBeNull();
});
