import type { AdvancedSearchOptions } from "./advancedSearchOptions";

export type SearchDraft = AdvancedSearchOptions & { query: string };

/** Normalize only after the configured repository names are known. */
export function normalizeSearchDraft(
    draft: SearchDraft,
    validRepoNames: readonly string[]
): SearchDraft {
    const valid = new Set(validRepoNames);
    const selected = new Set(draft.repos.filter((name) => valid.has(name)));
    return {
        ...draft,
        query: draft.query.trim(),
        fileRegexp: draft.fileRegexp.trim(),
        excludeFileRegexp: draft.excludeFileRegexp.trim(),
        repos: selected.size === valid.size ? [] : [...selected],
    };
}
