import type { ReactNode } from "react";
import { EmptyState } from "../shared/components/EmptyState";
import { ErrorMessage } from "../shared/components/ErrorMessage";
import { LoadingState } from "../shared/components/LoadingState";
import { useConfig } from "../useConfig";
import styles from "./AppShell.module.css";

type AppShellProps = {
    isExclusions: boolean;
    homeHref: string;
    exclusionsHref: string;
    children: ReactNode;
};

export function AppShell({
    isExclusions,
    homeHref,
    exclusionsHref,
    children,
}: AppShellProps) {
    const { config, isLoading, error, refresh } = useConfig();
    const title = config?.title || "Hound";
    const hasRepositories = !!config?.repos.length;

    return (
        <div className={styles.shell}>
            <header>
                {isExclusions ? (
                    <p className={styles.title}>{title}</p>
                ) : (
                    <h1 className={styles.title}>{title}</h1>
                )}
            </header>
            <main className={styles.main}>
                {!hasRepositories && isExclusions && <h1>Excluded files</h1>}
                <LoadingState
                    message={isLoading ? "Loading configuration…" : ""}
                />
                {error && (
                    <ErrorMessage
                        message={`Could not load configuration.${
                            error.rawMessage ? ` ${error.rawMessage}` : ""
                        }`}
                        onRetry={refresh}
                        retryLabel="Retry loading configuration"
                    />
                )}
                <div role="status">
                    {config && !hasRepositories && !isLoading && !error && (
                        <EmptyState message="No repositories are configured." />
                    )}
                </div>
                {hasRepositories ? (
                    children
                ) : (
                    <p>
                        <a href={isExclusions ? homeHref : exclusionsHref}>
                            {isExclusions ? "Home" : "Excluded files"}
                        </a>
                    </p>
                )}
            </main>
        </div>
    );
}
