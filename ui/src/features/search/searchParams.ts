import type { SearchOptions } from "../../searchStore";
import type { AdvancedSearchOptions } from "./advancedSearchOptions";

export type SearchDraft = AdvancedSearchOptions & { query: string };

function paramIsTrue(value: string | undefined): boolean {
    return ["fosho", "true", "1"].includes(value?.toLowerCase() ?? "");
}

function selectedRepos(repos: readonly string[]): string[] {
    return repos.filter((repo) => repo !== "" && repo !== "*");
}

export function parseSearchParams(search: string): SearchDraft {
    // As in the legacy parser, the last value wins for repeated keys.
    const params = Object.fromEntries(new URLSearchParams(search));
    return {
        query: params.q ?? "",
        fileRegexp: params.files ?? "",
        excludeFileRegexp: params.excludeFiles ?? "",
        ignoreCase: paramIsTrue(params.i),
        literalSearch: paramIsTrue(params.literal),
        repos: selectedRepos((params.repos ?? "").split(",")),
    };
}

/** Returns the encoded query string, without a leading question mark. */
export function serializeSearchParams(draft: SearchDraft): string {
    const params = new URLSearchParams();
    const repos = selectedRepos(draft.repos);
    if (draft.query !== "") params.set("q", draft.query);
    if (draft.ignoreCase) params.set("i", "1");
    if (draft.literalSearch) params.set("literal", "1");
    if (draft.fileRegexp !== "") params.set("files", draft.fileRegexp);
    if (draft.excludeFileRegexp !== "")
        params.set("excludeFiles", draft.excludeFileRegexp);
    if (repos.length > 0) params.set("repos", repos.join(","));
    return params.toString();
}

export function toSearchOptions(draft: SearchDraft): SearchOptions {
    return {
        query: draft.query,
        fileRegexp: draft.fileRegexp,
        excludeFileRegexp: draft.excludeFileRegexp,
        ignoreCase: draft.ignoreCase,
        literalSearch: draft.literalSearch,
        repos: draft.repos,
    };
}

/** `null` means an explicit filter matched nothing; `[]` means search all. */
export function resolveSearchRepos(
    repos: readonly string[],
    validRepoNames: readonly string[]
): string[] | null {
    const valid = new Set(validRepoNames);
    const selected = new Set(repos.filter((name) => valid.has(name)));
    if (repos.length > 0 && selected.size === 0) return null;
    return selected.size === valid.size ? [] : [...selected];
}

/** Trim patterns only on explicit form submission. */
export function normalizeSearchDraft(
    draft: SearchDraft,
    validRepoNames: readonly string[]
): SearchDraft {
    return {
        ...draft,
        query: draft.query.trim(),
        fileRegexp: draft.fileRegexp.trim(),
        excludeFileRegexp: draft.excludeFileRegexp.trim(),
        repos: resolveSearchRepos(draft.repos, validRepoNames) ?? [],
    };
}
