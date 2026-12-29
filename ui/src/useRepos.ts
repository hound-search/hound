import { useMemo } from "react";
import type { Repo } from "./gen/hound_pb";
import { repositoryDisplayName } from "./shared/repositoryLinks";
import { useConfig } from "./useConfig";

const emptyRepos: Repo[] = [];

export function useRepos() {
    const { config, isLoading, error, refresh } = useConfig();
    const repos = config?.repos ?? emptyRepos;
    const byName = useMemo(
        () => new Map(repos.map((repo) => [repo.name, repo])),
        [repos]
    );

    return useMemo(
        () => ({
            repos,
            isLoading,
            error,
            refresh,
            getRepo: (name: string) => byName.get(name),
            getDisplayName: (name: string) =>
                repositoryDisplayName(name, byName.get(name)),
        }),
        [repos, byName, isLoading, error, refresh]
    );
}
