import { useId } from "react";
import type { FileMatch, Repo, RepoSearchResult } from "../../../gen/hound_pb";
import type { RepoPagination } from "../../../searchStore";
import { Icon } from "../../../shared/components/Icon";
import { repositoryDisplayName } from "../../../shared/repositoryLinks";
import { FileResult } from "./FileResult";
import { LoadMoreResults } from "./LoadMoreResults";
import styles from "./RepositoryResults.module.css";

export type RepositoryResultsProps = {
    result: RepoSearchResult;
    repo?: Repo | null;
    /** Compiled from the submitted search. */
    pattern: RegExp | null;
    isFileExpanded: (file: FileMatch) => boolean;
    onToggleFile: (filename: string) => void;
    onSetAllExpanded: (expanded: boolean) => void;
    pagination?: RepoPagination;
    onLoadMore: () => void;
};

export function RepositoryResults({
    result,
    repo,
    pattern,
    isFileExpanded,
    onToggleFile,
    onSetAllExpanded,
    pagination,
    onLoadMore,
}: RepositoryResultsProps) {
    const headingId = useId();
    const filesId = useId();
    const name = repositoryDisplayName(result.repo, repo);
    const files = result.files.map((file) => ({
        file,
        expanded: isFileExpanded(file),
    }));
    const expandAll = !files.some(({ expanded }) => expanded);
    const bulkLabel = expandAll ? "Expand all files" : "Collapse all files";

    return (
        <section className={styles.repository} aria-labelledby={headingId}>
            <h2 id={headingId} className={styles.heading} aria-label={name}>
                {files.length > 0 ? (
                    <button
                        className={styles.action}
                        type="button"
                        aria-controls={filesId}
                        aria-label={`${bulkLabel} in ${name}`}
                        onClick={() => onSetAllExpanded(expandAll)}
                    >
                        <Icon
                            name="repo"
                            size={26}
                            className={styles.repoIcon}
                        />
                        <span>{name}</span>
                        <Icon name={expandAll ? "down" : "up"} />
                    </button>
                ) : (
                    name
                )}
            </h2>
            <ul id={filesId} className={styles.files} role="list">
                {files.map(({ file, expanded }) => (
                    <li key={file.filename} className={styles.file}>
                        <FileResult
                            file={file}
                            repo={repo}
                            revision={result.revision}
                            pattern={pattern}
                            expanded={expanded}
                            onToggle={() => onToggleFile(file.filename)}
                        />
                    </li>
                ))}
            </ul>
            <LoadMoreResults
                repositoryName={name}
                loadedFiles={result.files.length}
                availableFiles={result.filesWithMatch}
                pagination={pagination}
                onLoadMore={onLoadMore}
            />
        </section>
    );
}
