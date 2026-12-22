import { expect, it } from "vitest";
import {
    normalizeSearchDraft,
    parseSearchParams,
    resolveSearchRepos,
    serializeSearchParams,
    toSearchOptions,
    type SearchDraft,
} from "./searchParams";

const draft: SearchDraft = {
    query: "  search term  ",
    fileRegexp: "  ^src/  ",
    excludeFileRegexp: "  /vendor/\t",
    ignoreCase: true,
    literalSearch: true,
    repos: ["beta", "unknown", "beta", "alpha"],
};

it("trims text and filters and deduplicates repository identifiers without mutating the draft", () => {
    expect(normalizeSearchDraft(draft, ["alpha", "beta", "gamma"])).toEqual({
        query: "search term",
        fileRegexp: "^src/",
        excludeFileRegexp: "/vendor/",
        ignoreCase: true,
        literalSearch: true,
        repos: ["beta", "alpha"],
    });
    expect(draft.query).toBe("  search term  ");
    expect(draft.repos).toEqual(["beta", "unknown", "beta", "alpha"]);
});

it("normalizes all, none, and invalid selections to the all-repositories default", () => {
    const known = ["alpha", "beta"];
    expect(normalizeSearchDraft(draft, known).repos).toEqual([]);
    expect(normalizeSearchDraft({ ...draft, repos: [] }, known).repos).toEqual(
        []
    );
    expect(
        normalizeSearchDraft({ ...draft, repos: ["unknown"] }, known).repos
    ).toEqual([]);
    expect(normalizeSearchDraft(draft, []).repos).toEqual([]);
});

it("distinguishes an unavailable explicit repository filter from all repositories", () => {
    const known = ["alpha", "beta"];
    expect(resolveSearchRepos(["removed"], known)).toBeNull();
    expect(resolveSearchRepos(["removed"], [])).toBeNull();
    expect(resolveSearchRepos(["alpha", "removed", "alpha"], known)).toEqual([
        "alpha",
    ]);
    expect(resolveSearchRepos(["alpha", "beta"], known)).toEqual([]);
    expect(resolveSearchRepos([], known)).toEqual([]);
    expect(resolveSearchRepos([], [])).toEqual([]);
});

it("reads legacy booleans, wildcard repositories, plus spaces, and escaped regex text", () => {
    expect(
        parseSearchParams(
            "?q=first&q=cat+%2B+%3D&i=FoShO&literal=TRUE&files=%5C.go%24&excludeFiles=a%26b&repos=*"
        )
    ).toEqual({
        query: "cat + =",
        fileRegexp: "\\.go$",
        excludeFileRegexp: "a&b",
        ignoreCase: true,
        literalSearch: true,
        repos: [],
    });
    expect(parseSearchParams("?i=1&literal=nope&repos=alpha,,beta")).toEqual({
        query: "",
        fileRegexp: "",
        excludeFileRegexp: "",
        ignoreCase: true,
        literalSearch: false,
        repos: ["alpha", "beta"],
    });
});

it("round-trips punctuation, Unicode, and repository IDs before normalization", () => {
    const escaped = { ...draft, query: "雪 + x=y?! #", repos: ["a/b", "x&y"] };
    expect(parseSearchParams(serializeSearchParams(escaped))).toEqual(escaped);
    expect(serializeSearchParams(parseSearchParams("?repos=*&i=0"))).toBe("");
});

it("maps the draft to request options without adding pagination or statistics", () => {
    expect(toSearchOptions(draft)).toEqual(draft);
});
