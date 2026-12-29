import { createContext, useContext, useSyncExternalStore } from "react";
import type { createSearchStore } from "./searchStore";

export const SearchContext = createContext<
    ReturnType<typeof createSearchStore> | undefined
>(undefined);

function useSearchStore() {
    const store = useContext(SearchContext);
    if (store === undefined) {
        throw new Error("Search hooks must be used within a SearchProvider");
    }
    return store;
}

/** Subscribes to search results, statistics, and request/pagination states. */
export function useSearchState() {
    const store = useSearchStore();
    return useSyncExternalStore(store.subscribe, store.getSnapshot);
}

/** Stable actions without subscribing to result changes. */
export function useSearchActions() {
    return useSearchStore().actions;
}

export function useSearch() {
    return { ...useSearchState(), ...useSearchActions() };
}
