import { useMemo } from "react";
import type { Repo } from "./gen/hound_pb";
import { useHoundConfig } from "./useHoundConfig";

const emptyRepos: Repo[] = [];

export function useRepos() {
    const { config, isLoading, error, refresh } = useHoundConfig();
    const repos = config?.repos ?? emptyRepos;
    const byName = useMemo(() => new Map(repos.map(repo => [repo.name, repo])), [repos]);

    return useMemo(() => ({
        repos,
        isLoading,
        error,
        refresh,
        getRepo: (name: string) => byName.get(name),
        getDisplayName: (name: string) => byName.get(name)?.displayName || name,
    }), [repos, byName, isLoading, error, refresh]);
}
