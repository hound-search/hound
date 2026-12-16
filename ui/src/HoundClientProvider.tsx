import { useMemo } from "react";
import type { ReactNode } from "react";
import { createHoundClient } from "./client";
import type { HoundClient } from "./client";

import { HoundClientContext } from "./useHoundClient";

type HoundClientProviderProps = {
    children: ReactNode;
    client?: HoundClient;
};

/** Shares a client across the subtree. Pass a stable client to override the default. */
export function HoundClientProvider({ children, client }: HoundClientProviderProps) {
    const value = useMemo(() => client ?? createHoundClient(), [client]);

    return (
        <HoundClientContext.Provider value={value}>
            {children}
        </HoundClientContext.Provider>
    );
}
