import { createContext, useContext } from "react";
import type { HoundClient } from "./client";

export const HoundClientContext = createContext<HoundClient | undefined>(undefined);

export function useHoundClient(): HoundClient {
    const client = useContext(HoundClientContext);
    if (client === undefined) {
        throw new Error("useHoundClient must be used within a HoundClientProvider");
    }
    return client;
}
