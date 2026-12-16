import { createContext, useContext } from "react";
import type { ConnectError } from "@connectrpc/connect";
import type { GetConfigResponse } from "./gen/hound_pb";

export type ConfigState = {
    config: GetConfigResponse | undefined;
    isLoading: boolean;
    error: ConnectError | undefined;
    /** Fetch again; also retries a failed request. Keeps the last successful config. */
    refresh: () => void;
};

export const ConfigContext = createContext<ConfigState | undefined>(undefined);

export function useConfig(): ConfigState {
    const state = useContext(ConfigContext);
    if (state === undefined) {
        throw new Error("useConfig must be used within a ConfigProvider");
    }
    return state;
}
