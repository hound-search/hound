import { useMemo, useReducer, useState } from "react";
import type { Repo } from "../../../gen/hound_pb";
import type { SearchState } from "../../../searchStore";
import { EmptyState } from "../../../shared/components/EmptyState";
import { ErrorMessage } from "../../../shared/components/ErrorMessage";
import { LoadingState } from "../../../shared/components/LoadingState";
import {
    expansionReducer,
    initialExpansion,
    isFileExpanded,
} from "../expansion";
import { compileHighlightPattern } from "../highlighting";
import { initialRepositoryOrder } from "../resultOrder";
import { RepositoryResults } from "./RepositoryResults";
import { ResultsToolbar } from "./ResultsToolbar";
import styles from "./SearchResults.module.css";

export type SearchResultsProps = {
    state: Pick<
        SearchState,
        "status" | "request" | "results" | "error" | "pagination"
    >;
    getRepo: (name: string) => Repo | null | undefined;
    onLoadMore: (repo: string) => void;
    /** Retry the submitted search, not the current form draft. */
    onRetry?: () => void;
};

export function SearchResults({
    state,
    getRepo,
    onLoadMore,
    onRetry,
}: SearchResultsProps) {
    const { status, request, results, error } = state;
    const [submission, setSubmission] = useState({ request, key: 0 });
    // The store creates a fresh snapshot on every submission and retains it on
    // page updates. Reset the keyed result tree even if React skips loading.
    if (submission.request !== request) {
        setSubmission({ request, key: submission.key + 1 });
    }

    const hasResults = status === "success" && results.length > 0;
    const emptyMessage =
        status === "canceled"
            ? "Search canceled."
            : status === "success" && !hasResults
            ? "No results found."
            : "";

    return (
        <section aria-label="Search results" className={styles.results}>
            <div className={status === "loading" ? styles.feedback : undefined}>
                <LoadingState
                    message={status === "loading" ? "Searching…" : ""}
                />
            </div>
            <div
                role="status"
                aria-atomic="true"
                className={emptyMessage ? styles.outcome : undefined}
            >
                {emptyMessage && <EmptyState message={emptyMessage} />}
                {hasResults && (
                    <span className={styles.announcement}>
                        Search complete.
                    </span>
                )}
            </div>
            {status === "error" && (
                <div className={styles.failure}>
                    <ErrorMessage
                        message={`Could not complete the search.${
                            error?.rawMessage ? ` ${error.rawMessage}` : ""
                        }`}
                        onRetry={onRetry}
                        retryLabel="Retry search"
                    />
                </div>
            )}
            {hasResults && (
                <ResultGroups
                    key={submission.key}
                    state={state}
                    getRepo={getRepo}
                    onLoadMore={onLoadMore}
                />
            )}
        </section>
    );
}

function ResultGroups({
    state: { request, results, pagination },
    getRepo,
    onLoadMore,
}: Omit<SearchResultsProps, "onRetry">) {
    const [order] = useState(() => initialRepositoryOrder(results));
    const [expansion, dispatch] = useReducer(
        expansionReducer,
        initialExpansion
    );
    const { query, literalSearch, ignoreCase } = request ?? {};
    const pattern = useMemo(
        () =>
            query === undefined
                ? null
                : compileHighlightPattern({ query, literalSearch, ignoreCase }),
        [query, literalSearch, ignoreCase]
    );
    const byName = new Map(results.map((result) => [result.repo, result]));

    return (
        <div className={styles.groups}>
            {results.some((result) => result.files.length > 0) && (
                <ResultsToolbar
                    onExpandAll={() =>
                        dispatch({ type: "global", expanded: true })
                    }
                    onCollapseAll={() =>
                        dispatch({ type: "global", expanded: false })
                    }
                />
            )}
            {order.map((repo) => {
                const result = byName.get(repo);
                if (!result) return null;
                return (
                    <RepositoryResults
                        key={repo}
                        result={result}
                        repo={getRepo(repo)}
                        pattern={pattern}
                        isFileExpanded={(file) =>
                            isFileExpanded(expansion, repo, file)
                        }
                        onToggleFile={(filename) => {
                            const file = result.files.find(
                                (file) => file.filename === filename
                            );
                            if (file)
                                dispatch({ type: "toggle-file", repo, file });
                        }}
                        onSetAllExpanded={(expanded) =>
                            dispatch({ type: "repository", repo, expanded })
                        }
                        pagination={pagination.get(repo)}
                        onLoadMore={() => onLoadMore(repo)}
                    />
                );
            })}
        </div>
    );
}
