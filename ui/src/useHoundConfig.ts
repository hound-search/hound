import { createContext, useContext } from "react";
import type { ConnectError } from "@connectrpc/connect";
import type { GetConfigResponse } from "./gen/hound_pb";

export type HoundConfigState = {
    config: GetConfigResponse | undefined;
    isLoading: boolean;
    error: ConnectError | undefined;
    /** Fetch again; also retries a failed request. Keeps the last successful config. */
    refresh: () => void;
};

export const HoundConfigContext = createContext<HoundConfigState | undefined>(undefined);

export function useHoundConfig(): HoundConfigState {
    const state = useContext(HoundConfigContext);
    if (state === undefined) {
        throw new Error("useHoundConfig must be used within a HoundConfigProvider");
    }
    return state;
}
