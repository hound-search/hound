import type { RepoPagination } from "../../../searchStore";
import styles from "./LoadMoreResults.module.css";

export type LoadMoreResultsProps = {
    loadedFiles: number;
    availableFiles: number;
    pagination?: RepoPagination;
    onLoadMore: () => void;
};

export function LoadMoreResults({
    loadedFiles,
    availableFiles,
    pagination,
    onLoadMore,
}: LoadMoreResultsProps) {
    const isLoading = pagination?.isLoading ?? false;
    const error = isLoading ? undefined : pagination?.error;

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
                        {error ? "Retry loading files" : "Load more files"}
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
