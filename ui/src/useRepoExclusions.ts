import { useCallback, useEffect, useState } from "react";
import { ConnectError } from "@connectrpc/connect";
import type { HoundClient } from "./client";
import type { Exclusion } from "./gen/hound_pb";
import { useHoundClient } from "./useHoundClient";

export type RepoExclusionsState = {
    /** Empty until loaded or when the repository has no excluded files. */
    exclusions: Exclusion[];
    isLoading: boolean;
    error: ConnectError | undefined;
    /** Fetch again or retry, retaining any successfully loaded exclusions. */
    refresh: () => void;
};

type RequestState = Omit<RepoExclusionsState, "refresh"> & {
    client: HoundClient;
    repo: string;
};

/** Fetches on selection. Omit repo (or pass an empty string) to disable fetching. */
export function useRepoExclusions(repo?: string | null): RepoExclusionsState {
    const client = useHoundClient();
    const name = repo ?? "";
    const [revision, setRevision] = useState(0);
    const [state, setState] = useState<RequestState>({
        client,
        repo: name,
        exclusions: [],
        isLoading: !!name,
        error: undefined,
    });
    const refresh = useCallback(() => {
        if (name) setRevision((value) => value + 1);
    }, [name]);

    useEffect(() => {
        const controller = new AbortController();
        setState((previous) => ({
            client,
            repo: name,
            exclusions:
                name && previous.client === client && previous.repo === name
                    ? previous.exclusions
                    : [],
            isLoading: !!name,
            error: undefined,
        }));

        async function load() {
            try {
                const response = await client.getExclusions(
                    { repo: name },
                    { signal: controller.signal }
                );
                if (!controller.signal.aborted) {
                    setState({
                        client,
                        repo: name,
                        exclusions: response.exclusions,
                        isLoading: false,
                        error: undefined,
                    });
                }
            } catch (error) {
                if (!controller.signal.aborted) {
                    setState((previous) => ({
                        ...previous,
                        isLoading: false,
                        error: ConnectError.from(error),
                    }));
                }
            }
        }
        if (name) void load();
        return () => controller.abort();
    }, [client, name, revision]);

    // Never display exclusions or errors for a different repository/server.
    const current = state.client === client && state.repo === name;
    return {
        exclusions: current && name ? state.exclusions : [],
        isLoading: !!name && (!current || state.isLoading),
        error: current && name ? state.error : undefined,
        refresh,
    };
}
