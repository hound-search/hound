import { createContext, useContext } from "react";
import type { Client } from "./client";

export const ClientContext = createContext<Client | undefined>(undefined);

export function useClient(): Client {
    const client = useContext(ClientContext);
    if (client === undefined) {
        throw new Error("useClient must be used within a ClientProvider");
    }
    return client;
}
