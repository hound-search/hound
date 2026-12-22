import { expect, it } from "vitest";
import { normalizeSearchDraft, type SearchDraft } from "./searchParams";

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
