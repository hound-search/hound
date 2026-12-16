import { useCallback, useEffect, useRef, useState } from "react";
import { ConnectError } from "@connectrpc/connect";
import type { HoundClient } from "./client";
import type { UpdateResponse } from "./gen/hound_pb";
import { useHoundClient } from "./useHoundClient";

export type RepoUpdateState = {
    isPending: boolean;
    error: ConnectError | undefined;
    /** Per-repository acceptance results, not indexing completion. */
    updated: UpdateResponse["updated"] | undefined;
    /** Omit repos or pass [] to request updates for all indexed repositories. */
    update: (repos?: readonly string[]) => Promise<void>;
};

type RequestState = Omit<RepoUpdateState, "update"> & { client: HoundClient };

/** Explicit mutation. Each hook permits one pending request; overlapping calls are ignored. */
export function useRepoUpdate(): RepoUpdateState {
    const client = useHoundClient();
    const [state, setState] = useState<RequestState>({
        client,
        isPending: false,
        error: undefined,
        updated: undefined,
    });
    const pending = useRef<
        { client: HoundClient; controller: AbortController } | undefined
    >(undefined);

    // Reset client-owned state before exposing results from another server.
    if (state.client !== client) {
        setState({
            client,
            isPending: false,
            error: undefined,
            updated: undefined,
        });
    }

    useEffect(
        () => () => {
            if (pending.current?.client === client) {
                pending.current.controller.abort();
                pending.current = undefined;
            }
        },
        [client]
    );

    const update = useCallback(
        async (repos: readonly string[] = []) => {
            if (pending.current?.client === client) return;
            pending.current?.controller.abort();
            const controller = new AbortController();
            const request = { client, controller };
            pending.current = request;
            setState({
                client,
                isPending: true,
                error: undefined,
                updated: undefined,
            });
            try {
                const response = await client.update(
                    { repos: [...new Set(repos)] },
                    { signal: controller.signal }
                );
                if (!controller.signal.aborted) {
                    setState({
                        client,
                        isPending: false,
                        error: undefined,
                        updated: response.updated,
                    });
                }
            } catch (error) {
                if (!controller.signal.aborted) {
                    setState({
                        client,
                        isPending: false,
                        error: ConnectError.from(error),
                        updated: undefined,
                    });
                }
            } finally {
                if (pending.current === request) pending.current = undefined;
            }
        },
        [client]
    );

    const current = state.client === client;
    return {
        isPending: current && state.isPending,
        error: current ? state.error : undefined,
        updated: current ? state.updated : undefined,
        update,
    };
}
