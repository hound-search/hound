import { create } from "@bufbuild/protobuf";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { RepoSchema } from "../../../gen/hound_pb";
import type { SearchDraft } from "../searchParams";
import { SearchForm } from "./SearchForm";

const empty: SearchDraft = {
    query: "",
    fileRegexp: "",
    excludeFileRegexp: "",
    ignoreCase: false,
    literalSearch: false,
    repos: [],
};
const repos = [
    create(RepoSchema, { name: "hound", displayName: "Hound" }),
    create(RepoSchema, { name: "other" }),
];
const query = () =>
    screen.getByRole<HTMLInputElement>("searchbox", { name: "Search query" });
const advanced = () => screen.getByRole("button", { name: "Advanced search" });
const search = () =>
    screen.getByRole<HTMLButtonElement>("button", { name: "Search" });
const repositorySelect = () =>
    screen.getByRole<HTMLSelectElement>("listbox", { name: "Repositories" });

afterEach(cleanup);

it("focuses the query and submits a normalized snapshot only on native form submission", () => {
    const onSubmit = vi.fn();
    render(
        <SearchForm initialDraft={empty} repos={repos} onSubmit={onSubmit} />
    );
    expect(document.activeElement).toBe(query());
    expect(search().type).toBe("submit");
    expect(search().form).toBe(screen.getByRole("search"));

    fireEvent.change(query(), { target: { value: "  example  " } });
    fireEvent.click(advanced());
    const include = screen.getByRole<HTMLInputElement>("textbox", {
        name: "Include file paths (regex)",
    });
    fireEvent.change(include, { target: { value: " ^src/ " } });
    fireEvent.change(
        screen.getByRole("textbox", { name: "Exclude file paths (regex)" }),
        { target: { value: " vendor/ " } }
    );
    fireEvent.click(screen.getByRole("checkbox", { name: "Ignore case" }));
    fireEvent.click(
        screen.getByRole("checkbox", { name: "Use string literally" })
    );
    repositorySelect().options[0].selected = true;
    fireEvent.change(repositorySelect());
    fireEvent.click(advanced());
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.click(search());
    expect(onSubmit).toHaveBeenCalledExactlyOnceWith({
        query: "example",
        fileRegexp: "^src/",
        excludeFileRegexp: "vendor/",
        ignoreCase: true,
        literalSearch: true,
        repos: ["hound"],
    });
    expect(query().value).toBe("  example  ");
    expect(include.value).toBe(" ^src/ ");
    fireEvent.change(query(), { target: { value: "new draft" } });
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith(
        expect.objectContaining({ query: "example" })
    );
});

it("uses legacy arrow navigation without submitting or losing filters", () => {
    const onSubmit = vi.fn();
    render(
        <SearchForm initialDraft={empty} repos={repos} onSubmit={onSubmit} />
    );
    const include = () =>
        screen.getByRole("textbox", { name: "Include file paths (regex)" });

    expect(query().placeholder).toBe("Search by Regexp");
    fireEvent.keyDown(query(), { key: "ArrowDown" });
    expect(document.activeElement).toBe(include());
    fireEvent.keyDown(include(), { key: "ArrowUp" });
    expect(document.activeElement).toBe(query());
    expect(advanced().getAttribute("aria-expanded")).toBe("false");

    fireEvent.keyDown(query(), { key: "ArrowDown" });
    fireEvent.change(include(), { target: { value: "^src/" } });
    fireEvent.keyDown(include(), { key: "ArrowUp" });
    expect(document.activeElement).toBe(query());
    expect(advanced().getAttribute("aria-expanded")).toBe("true");
    fireEvent.keyDown(query(), { key: "ArrowUp" });
    expect(advanced().getAttribute("aria-expanded")).toBe("false");
    fireEvent.keyDown(query(), { key: "ArrowDown" });
    expect(include()).toHaveProperty("value", "^src/");
    expect(onSubmit).not.toHaveBeenCalled();
});

it("reports an empty trimmed query so the page can clear existing results locally", () => {
    const onSubmit = vi.fn();
    render(
        <SearchForm
            initialDraft={{ ...empty, query: "   " }}
            repos={repos}
            onSubmit={onSubmit}
        />
    );
    expect(fireEvent.submit(screen.getByRole("search"))).toBe(false);
    expect(onSubmit).toHaveBeenCalledExactlyOnceWith(empty);
});

it("resets the draft and disclosure only on an explicit restoration, without refocusing", () => {
    const restored = { ...empty, query: "from URL", repos: ["hound"] };
    const onSubmit = vi.fn();
    const { rerender } = render(
        <SearchForm initialDraft={restored} repos={repos} onSubmit={onSubmit} />
    );
    expect(advanced().getAttribute("aria-expanded")).toBe("true");
    expect(repositorySelect().value).toBe("hound");
    fireEvent.change(query(), { target: { value: "unsaved" } });
    fireEvent.click(advanced());
    advanced().focus();

    rerender(
        <SearchForm
            initialDraft={restored}
            repos={[...repos]}
            onSubmit={vi.fn()}
        />
    );
    expect(query().value).toBe("unsaved");
    expect(advanced().getAttribute("aria-expanded")).toBe("false");

    // Restoring the same URL still replaces local edits.
    rerender(
        <SearchForm
            initialDraft={{ ...restored }}
            repos={repos}
            onSubmit={onSubmit}
        />
    );
    expect(query().value).toBe("from URL");
    expect(advanced().getAttribute("aria-expanded")).toBe("true");
    expect(repositorySelect().value).toBe("hound");
    expect(document.activeElement).toBe(advanced());

    rerender(
        <SearchForm initialDraft={empty} repos={repos} onSubmit={onSubmit} />
    );
    expect(query().value).toBe("");
    expect(advanced().getAttribute("aria-expanded")).toBe("false");
    expect(onSubmit).not.toHaveBeenCalled();
});

it("waits for repository configuration without dropping restored selections or local edits", () => {
    const restored = {
        ...empty,
        query: "original",
        repos: ["hound", "unknown"],
    };
    const onSubmit = vi.fn();
    const { rerender } = render(
        <SearchForm initialDraft={restored} onSubmit={onSubmit} />
    );
    expect(search().disabled).toBe(true);
    expect(repositorySelect().disabled).toBe(true);
    fireEvent.change(query(), { target: { value: "updated" } });
    fireEvent.submit(screen.getByRole("search"));
    expect(onSubmit).not.toHaveBeenCalled();

    rerender(
        <SearchForm initialDraft={restored} repos={repos} onSubmit={onSubmit} />
    );
    expect(query().value).toBe("updated");
    expect(repositorySelect().value).toBe("hound");
    expect(search().disabled).toBe(false);
    fireEvent.click(search());
    expect(onSubmit).toHaveBeenCalledExactlyOnceWith({
        ...empty,
        query: "updated",
        repos: ["hound"],
    });
});
