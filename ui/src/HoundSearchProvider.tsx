import { useEffect, useMemo } from "react";
import type { ReactNode } from "react";
import { createSearchStore } from "./searchStore";
import { useHoundClient } from "./useHoundClient";
import { HoundSearchContext } from "./useHoundSearch";

export function HoundSearchProvider({ children }: { children: ReactNode }) {
    const client = useHoundClient();
    const store = useMemo(() => createSearchStore(client), [client]);
    useEffect(() => () => store.actions.cancel(), [store]);

    return <HoundSearchContext.Provider value={store}>{children}</HoundSearchContext.Provider>;
}
