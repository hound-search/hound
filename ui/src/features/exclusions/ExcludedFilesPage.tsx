import { useId, useState } from "react";
import { EmptyState } from "../../shared/components/EmptyState";
import { ErrorMessage } from "../../shared/components/ErrorMessage";
import { LoadingState } from "../../shared/components/LoadingState";
import { useRepoExclusions } from "../../useRepoExclusions";
import { useRepos } from "../../useRepos";
import styles from "./ExcludedFilesPage.module.css";
import { ExcludedFilesTable } from "./ExcludedFilesTable";

export type ExcludedFilesPageProps = { homeHref?: string };

export function ExcludedFilesPage({ homeHref = "/" }: ExcludedFilesPageProps) {
    const headingId = useId();
    const selectId = useId();
    const { repos, getRepo, getDisplayName } = useRepos();
    const [selectedName, setSelectedName] = useState("");
    const repo = selectedName ? getRepo(selectedName) : undefined;
    // If the configuration changes, do not keep or query an unavailable repo.
    if (selectedName && !repo) {
        setSelectedName("");
    }
    const { exclusions, isLoading, error, refresh } = useRepoExclusions(
        repo?.name
    );
    const hasResponse = !!repo && !isLoading;
    const hasExclusions = exclusions.length > 0;

    return (
        <section className={styles.page} aria-labelledby={headingId}>
            <header className={styles.header}>
                <a className={styles.home} href={homeHref}>
                    Home
                </a>
                <h1 id={headingId}>Excluded files</h1>
            </header>
            <div className={styles.field}>
                <label htmlFor={selectId}>Repository</label>
                <select
                    className={styles.select}
                    id={selectId}
                    value={repo?.name ?? ""}
                    onChange={(event) =>
                        setSelectedName(event.currentTarget.value)
                    }
                    disabled={repos.length === 0}
                >
                    <option value="">Select a repository</option>
                    {repos.map(({ name }) => (
                        <option key={name} value={name}>
                            {getDisplayName(name)}
                        </option>
                    ))}
                </select>
            </div>
            <div>
                <LoadingState
                    message={isLoading ? "Loading excluded files…" : ""}
                />
                {!repo && repos.length > 0 && (
                    <EmptyState message="Select a repository to view its excluded files." />
                )}
                <div role="status">
                    {hasResponse && !error && !hasExclusions && (
                        <EmptyState message="No excluded files in this repository." />
                    )}
                </div>
                {hasResponse && error && (
                    <ErrorMessage
                        message={`Could not load excluded files.${
                            error.rawMessage ? ` ${error.rawMessage}` : ""
                        }`}
                        onRetry={refresh}
                        retryLabel="Retry loading excluded files"
                    />
                )}
                {hasResponse && !error && hasExclusions && (
                    <ExcludedFilesTable exclusions={exclusions} repo={repo} />
                )}
            </div>
        </section>
    );
}
