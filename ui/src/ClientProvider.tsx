import type { ReactNode } from "react";
import { useMemo } from "react";
import type { Client } from "./client";
import { createClient } from "./client";

import { ClientContext } from "./useClient";

type ClientProviderProps = {
    children: ReactNode;
    client?: Client;
};

/** Shares a client across the subtree. Pass a stable client to override the default. */
export function ClientProvider({ children, client }: ClientProviderProps) {
    const value = useMemo(() => client ?? createClient(), [client]);

    return (
        <ClientContext.Provider value={value}>
            {children}
        </ClientContext.Provider>
    );
}
