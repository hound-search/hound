import { useCallback, useEffect, useState } from "react";
import { ConnectError } from "@connectrpc/connect";
import type { Client } from "./client";
import type { Exclusion } from "./gen/hound_pb";
import { useClient } from "./useClient";

export type RepoExclusionsState = {
    /** Empty until loaded or when the repository has no excluded files. */
    exclusions: Exclusion[];
    isLoading: boolean;
    error: ConnectError | undefined;
    /** Fetch again or retry, retaining any successfully loaded exclusions. */
    refresh: () => void;
};

type RequestState = Omit<RepoExclusionsState, "refresh"> & {
    client: Client;
    repo: string;
    revision: number;
};

function initialRequest(
    client: Client,
    repo: string,
    revision: number
): RequestState {
    return {
        client,
        repo,
        revision,
        exclusions: [],
        isLoading: !!repo,
        error: undefined,
    };
}

/** Fetches on selection. Omit repo (or pass an empty string) to disable fetching. */
export function useRepoExclusions(repo?: string | null): RepoExclusionsState {
    const client = useClient();
    const name = repo ?? "";
    const [state, setState] = useState(() => initialRequest(client, name, 0));
    const { revision, exclusions, isLoading, error } = state;

    // Reset before committing results for a different repository or server.
    if (state.client !== client || state.repo !== name) {
        setState(initialRequest(client, name, revision + 1));
    }

    const refresh = useCallback(() => {
        if (!name) return;
        setState((previous) =>
            previous.repo === name
                ? {
                      ...previous,
                      revision: previous.revision + 1,
                      isLoading: true,
                      error: undefined,
                  }
                : previous
        );
    }, [name]);

    useEffect(() => {
        if (!name) return;
        const controller = new AbortController();

        function settle(
            exclusions: Exclusion[] | undefined,
            error: ConnectError | undefined
        ) {
            if (controller.signal.aborted) return;
            setState((previous) =>
                previous.revision === revision
                    ? {
                          ...previous,
                          exclusions: exclusions ?? previous.exclusions,
                          isLoading: false,
                          error,
                      }
                    : previous
            );
        }

        async function load() {
            try {
                const response = await client.getExclusions(
                    { repo: name },
                    { signal: controller.signal }
                );
                settle(response.exclusions, undefined);
            } catch (error) {
                settle(undefined, ConnectError.from(error));
            }
        }
        void load();
        return () => controller.abort();
    }, [client, name, revision]);

    return { exclusions, isLoading, error, refresh };
}
