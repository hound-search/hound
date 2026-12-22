import { useEffect, useRef, useState } from "react";
import type { Repo } from "../../../gen/hound_pb";
import type { SearchActions } from "../../../searchStore";
import {
    normalizeSearchRepos,
    parseSearchParams,
    serializeSearchParams,
    toSearchOptions,
    type SearchDraft,
} from "../searchParams";

type UrlSearchActions = Pick<SearchActions, "search" | "clear">;

function readDraft(): SearchDraft {
    return parseSearchParams(window.location.search);
}

function run(draft: SearchDraft, actions: UrlSearchActions) {
    if (draft.query === "") actions.clear();
    else void actions.search(toSearchOptions(draft));
}

export function useSearchUrlState(
    repos: readonly Repo[] | undefined,
    actions: UrlSearchActions
) {
    const [restoredDraft, setRestoredDraft] = useState(readDraft);
    const pending = useRef<SearchDraft | undefined>(restoredDraft);
    const appliedActions = useRef<UrlSearchActions | undefined>(undefined);

    useEffect(() => {
        function restore() {
            const draft = readDraft();
            pending.current = draft;
            setRestoredDraft(draft);
        }
        window.addEventListener("popstate", restore);
        return () => window.removeEventListener("popstate", restore);
    }, []);

    useEffect(() => {
        if (repos === undefined) return;
        const restoration = pending.current;

        // Defer until effect replay has finished so StrictMode cannot start and
        // then cancel the only search for this history entry.
        let active = true;
        queueMicrotask(() => {
            if (!active || pending.current !== restoration) return;
            if (restoration !== undefined) {
                if (restoration !== restoredDraft) return;
            } else if (appliedActions.current === actions) {
                return;
            }

            // A replacement store needs the current submitted URL, not the
            // form draft. Leave the restoration snapshot untouched in this case.
            const draft = restoration ?? readDraft();
            pending.current = undefined;
            appliedActions.current = actions;
            // Shared patterns can contain meaningful leading or trailing spaces.
            run(
                {
                    ...draft,
                    repos: normalizeSearchRepos(
                        draft.repos,
                        repos.map((repo) => repo.name)
                    ),
                },
                actions
            );
        });
        return () => {
            active = false;
        };
    }, [actions, repos, restoredDraft]);

    function submit(normalizedDraft: SearchDraft) {
        if (repos === undefined) return;
        const url = new URL(window.location.href);
        url.search = serializeSearchParams(normalizedDraft);
        window.history.pushState(null, "", url);
        pending.current = undefined;
        appliedActions.current = actions;
        run(normalizedDraft, actions);
    }

    return { restoredDraft, submit };
}
