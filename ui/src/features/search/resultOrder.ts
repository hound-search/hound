import type { RepoSearchResult } from "../../gen/hound_pb";

/** Capture the legacy ordering from the initial page, not from later file counts. */
export function initialRepositoryOrder(
    results: readonly RepoSearchResult[]
): string[] {
    return [...results]
        .sort(
            (a, b) =>
                b.files.length - a.files.length || a.repo.localeCompare(b.repo)
        )
        .map(({ repo }) => repo);
}
