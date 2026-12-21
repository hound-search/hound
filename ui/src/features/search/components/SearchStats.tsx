import type { SearchStats as SearchStatsData } from "../../../gen/hound_pb";
import {
    durationToMilliseconds,
    formatCount,
    formatMilliseconds,
} from "../../../shared/formatters";
import styles from "./SearchStats.module.css";

export type SearchStatsProps = {
    elapsedMs?: number;
    stats?: SearchStatsData;
    exclusionsHref: string;
};

export function SearchStats({
    elapsedMs,
    stats,
    exclusionsHref,
}: SearchStatsProps) {
    return (
        <div className={styles.bar}>
            <a href={exclusionsHref} className={styles.exclusionsLink}>
                Excluded files
            </a>
            {(elapsedMs !== undefined || stats !== undefined) && (
                <dl className={styles.stats}>
                    {elapsedMs !== undefined && (
                        <div className={styles.metric}>
                            <dt>Client time</dt>
                            <dd>{formatMilliseconds(elapsedMs)}</dd>
                        </div>
                    )}
                    {stats?.duration && (
                        <div className={styles.metric}>
                            <dt>Server time</dt>
                            <dd>
                                {formatMilliseconds(
                                    durationToMilliseconds(stats.duration)
                                )}
                            </dd>
                        </div>
                    )}
                    {stats && (
                        <div className={styles.metric}>
                            <dt>Files opened</dt>
                            <dd>{formatCount(stats.filesOpened)}</dd>
                        </div>
                    )}
                </dl>
            )}
        </div>
    );
}
