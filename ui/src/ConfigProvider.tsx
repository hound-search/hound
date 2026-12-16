import { ConnectError } from "@connectrpc/connect";
import type { ReactNode } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { Client } from "./client";
import { useClient } from "./useClient";
import type { ConfigState } from "./useConfig";
import { ConfigContext } from "./useConfig";

type RequestState = Omit<ConfigState, "refresh"> & { client: Client };

export function ConfigProvider({ children }: { children: ReactNode }) {
    const client = useClient();
    const [revision, setRevision] = useState(0);
    const [state, setState] = useState<RequestState>({
        client,
        config: undefined,
        isLoading: true,
        error: undefined,
    });
    const refresh = useCallback(() => setRevision((value) => value + 1), []);

    useEffect(() => {
        const controller = new AbortController();
        setState((previous) => ({
            client,
            config: previous.client === client ? previous.config : undefined,
            isLoading: true,
            error: undefined,
        }));

        async function load() {
            try {
                const config = await client.getConfig(
                    {},
                    { signal: controller.signal }
                );
                if (!controller.signal.aborted) {
                    setState({
                        client,
                        config,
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
        void load();
        return () => controller.abort();
    }, [client, revision]);

    // Never expose configuration belonging to a replaced client.
    const config = state.client === client ? state.config : undefined;
    useEffect(() => {
        if (config === undefined) return;
        const previousTitle = document.title;
        document.title = config.title;
        return () => {
            document.title = previousTitle;
        };
    }, [config]);

    const value = useMemo<ConfigState>(
        () => ({
            config,
            isLoading: state.client !== client || state.isLoading,
            error: state.client === client ? state.error : undefined,
            refresh,
        }),
        [client, config, state, refresh]
    );

    return (
        <ConfigContext.Provider value={value}>
            {children}
        </ConfigContext.Provider>
    );
}
