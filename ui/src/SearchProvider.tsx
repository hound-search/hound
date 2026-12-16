import type { ReactNode } from "react";
import { useEffect, useMemo } from "react";
import { createSearchStore } from "./searchStore";
import { useClient } from "./useClient";
import { SearchContext } from "./useSearch";

export function SearchProvider({ children }: { children: ReactNode }) {
    const client = useClient();
    const store = useMemo(() => createSearchStore(client), [client]);
    useEffect(() => () => store.actions.cancel(), [store]);

    return (
        <SearchContext.Provider value={store}>
            {children}
        </SearchContext.Provider>
    );
}
