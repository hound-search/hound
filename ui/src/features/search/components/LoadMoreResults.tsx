import { MAX_LOAD_MORE_FILES, type RepoPagination } from "../../../searchStore";
import { formatCount } from "../../../shared/formatters";
import styles from "./LoadMoreResults.module.css";

export type LoadMoreResultsProps = {
    repositoryName: string;
    loadedFiles: number;
    availableFiles: number;
    pagination?: RepoPagination;
    onLoadMore: () => void;
};

export function LoadMoreResults({
    repositoryName,
    loadedFiles,
    availableFiles,
    pagination,
    onLoadMore,
}: LoadMoreResultsProps) {
    const isLoading = pagination?.isLoading ?? false;
    const error = isLoading ? undefined : pagination?.error;

    const loadLabel =
        availableFiles - loadedFiles <= MAX_LOAD_MORE_FILES
            ? `Load all ${formatCount(
                  availableFiles
              )} matches in ${repositoryName}`
            : `Load more matches in ${repositoryName}`;

    return (
        <div className={styles.pagination}>
            <div className={styles.controls}>
                <p className={styles.status} role="status" aria-atomic="true">
                    Showing {loadedFiles} of {availableFiles} matching files.
                    {isLoading && " Loading more files…"}
                </p>
                {pagination?.hasMore && (
                    <button
                        className={styles.action}
                        type="button"
                        disabled={isLoading}
                        onClick={onLoadMore}
                    >
                        {error
                            ? "Retry loading files"
                            : isLoading
                            ? "Loading more files…"
                            : loadLabel}
                    </button>
                )}
            </div>
            {error && (
                <p className={styles.error} role="alert">
                    Could not load more files.
                    {error.rawMessage && ` ${error.rawMessage}`}
                </p>
            )}
        </div>
    );
}
