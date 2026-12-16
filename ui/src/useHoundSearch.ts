import { createContext, useContext, useSyncExternalStore } from "react";
import type { createSearchStore } from "./searchStore";

export const HoundSearchContext = createContext<ReturnType<typeof createSearchStore> | undefined>(undefined);

function useSearchStore() {
    const store = useContext(HoundSearchContext);
    if (store === undefined) {
        throw new Error("Search hooks must be used within a HoundSearchProvider");
    }
    return store;
}

/** Subscribes to search results, statistics, and request/pagination states. */
export function useHoundSearchState() {
    const store = useSearchStore();
    return useSyncExternalStore(store.subscribe, store.getSnapshot);
}

/** Stable actions without subscribing to result changes. */
export function useHoundSearchActions() {
    return useSearchStore().actions;
}

export function useHoundSearch() {
    return { ...useHoundSearchState(), ...useHoundSearchActions() };
}
