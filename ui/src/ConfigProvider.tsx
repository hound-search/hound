import { ConnectError } from "@connectrpc/connect";
import type { ReactNode } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { Client } from "./client";
import { useClient } from "./useClient";
import type { ConfigState } from "./useConfig";
import { ConfigContext } from "./useConfig";

type RequestState = Omit<ConfigState, "refresh"> & {
    client: Client;
    revision: number;
};

function pendingConfig(client: Client, revision: number): RequestState {
    return {
        client,
        revision,
        config: undefined,
        isLoading: true,
        error: undefined,
    };
}

export function ConfigProvider({ children }: { children: ReactNode }) {
    const client = useClient();
    const [state, setState] = useState(() => pendingConfig(client, 0));
    const { revision, config, isLoading, error } = state;

    // Reset before rendering consumers, without remounting them or exposing stale config.
    if (state.client !== client) {
        setState(pendingConfig(client, revision + 1));
    }

    const refresh = useCallback(() => {
        setState((previous) => ({
            ...previous,
            revision: previous.revision + 1,
            isLoading: true,
            error: undefined,
        }));
    }, []);

    useEffect(() => {
        const controller = new AbortController();

        function settle(result: Pick<RequestState, "config" | "error">) {
            if (controller.signal.aborted) return;
            setState((previous) =>
                previous.revision === revision
                    ? {
                          ...previous,
                          config: result.config ?? previous.config,
                          error: result.error,
                          isLoading: false,
                      }
                    : previous
            );
        }

        async function load() {
            try {
                const config = await client.getConfig(
                    {},
                    { signal: controller.signal }
                );
                settle({ config, error: undefined });
            } catch (error) {
                settle({ config: undefined, error: ConnectError.from(error) });
            }
        }
        void load();
        return () => controller.abort();
    }, [client, revision]);
    useEffect(() => {
        if (config === undefined) return;
        const previousTitle = document.title;
        document.title = config.title;
        return () => {
            document.title = previousTitle;
        };
    }, [config]);

    const value = useMemo<ConfigState>(
        () => ({ config, isLoading, error, refresh }),
        [config, isLoading, error, refresh]
    );

    return (
        <ConfigContext.Provider value={value}>
            {children}
        </ConfigContext.Provider>
    );
}
