import { useConfig } from "../../useConfig";
import { useRepos } from "../../useRepos";
import { useSearchActions, useSearchState } from "../../useSearch";
import { SearchForm } from "./components/SearchForm";
import { SearchResults } from "./components/SearchResults";
import { SearchStats } from "./components/SearchStats";
import { useSearchUrlState } from "./hooks/useSearchUrlState";
import styles from "./SearchPage.module.css";

export type SearchPageProps = { exclusionsHref?: string };

export function SearchPage({
    exclusionsHref = "/excluded_files.html",
}: SearchPageProps) {
    const { config } = useConfig();
    const { getRepo } = useRepos();
    const actions = useSearchActions();
    const state = useSearchState();
    const { restoredDraft, submit } = useSearchUrlState(config?.repos, actions);

    function retry() {
        if (!state.request) return;
        const {
            $typeName: _typeName,
            fileOffset: _fileOffset,
            ...options
        } = state.request;
        void actions.search(options);
    }

    return (
        <div className={styles.page}>
            <SearchForm
                initialDraft={restoredDraft}
                repos={config?.repos}
                onSubmit={submit}
            />
            <SearchStats
                elapsedMs={state.elapsedMs}
                stats={state.stats}
                exclusionsHref={exclusionsHref}
            />
            <SearchResults
                state={state}
                getRepo={getRepo}
                onLoadMore={actions.loadMore}
                onRetry={state.request ? retry : undefined}
            />
        </div>
    );
}
