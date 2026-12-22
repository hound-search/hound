import { create } from "@bufbuild/protobuf";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { RepoSchema, type Repo } from "../../../gen/hound_pb";
import { useSearchUrlState } from "./useSearchUrlState";

const repos = [create(RepoSchema, { name: "hound" })];
const callbacks = () => ({
    search: vi.fn().mockResolvedValue(undefined),
    clear: vi.fn(),
    completeEmptySearch: vi.fn(),
});

afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.history.replaceState(null, "", "/");
});

it("starts only one initial search if config is already available during StrictMode effect replay", async () => {
    window.history.replaceState(null, "", "/?q=initial");
    const pushState = vi.spyOn(window.history, "pushState");
    const actions = callbacks();
    const { rerender } = renderHook(() => useSearchUrlState(repos, actions), {
        wrapper: StrictMode,
    });
    await waitFor(() =>
        expect(actions.search).toHaveBeenCalledExactlyOnceWith(
            expect.objectContaining({ query: "initial" })
        )
    );
    rerender();
    expect(actions.search).toHaveBeenCalledTimes(1);
    expect(pushState).not.toHaveBeenCalled();
});

it("searches a whitespace-only URL query rather than clearing it", async () => {
    window.history.replaceState(null, "", "/?q=%20%20&literal=1");
    const actions = callbacks();
    renderHook(() => useSearchUrlState(repos, actions));
    await waitFor(() =>
        expect(actions.search).toHaveBeenCalledExactlyOnceWith(
            expect.objectContaining({ query: "  ", literalSearch: true })
        )
    );
    expect(actions.clear).not.toHaveBeenCalled();
});

it("runs only the latest location if history changes before configuration arrives", async () => {
    window.history.replaceState(null, "", "/?q=initial");
    const actions = callbacks();
    const { result, rerender } = renderHook(
        ({ config }: { config?: readonly Repo[] }) =>
            useSearchUrlState(config, actions),
        { initialProps: {} }
    );
    act(() => {
        window.history.replaceState(null, "", "/?q=later");
        window.dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(result.current.restoredDraft.query).toBe("later");
    expect(actions.search).not.toHaveBeenCalled();
    rerender({ config: repos });
    await waitFor(() =>
        expect(actions.search).toHaveBeenCalledExactlyOnceWith(
            expect.objectContaining({ query: "later" })
        )
    );
});
