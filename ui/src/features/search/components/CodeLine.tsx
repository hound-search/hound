import type { Repo } from "../../../gen/hound_pb";
import { repositoryFileUrl } from "../../../shared/repositoryLinks";
import styles from "./CodeLine.module.css";
import { HighlightedText } from "./HighlightedText";

export type CodeLineData = {
    number: number;
    content: string;
    isMatch: boolean;
};

export type CodeLineProps = {
    line: CodeLineData;
    repo?: Repo | null;
    filename: string;
    revision?: string;
    /** Compiled once from the submitted search by the results owner. */
    pattern: RegExp | null;
};

export function CodeLine({
    line,
    repo,
    filename,
    revision,
    pattern,
}: CodeLineProps) {
    const href = repositoryFileUrl(repo, filename, line.number, revision);
    return (
        <div className={styles.line}>
            {href ? (
                <a
                    className={styles.number}
                    href={href}
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-label={`Line ${line.number} in ${filename}`}
                >
                    {line.number}
                </a>
            ) : (
                <span className={styles.number}>{line.number}</span>
            )}
            <code className={styles.content}>
                <HighlightedText
                    text={line.content}
                    pattern={line.isMatch ? pattern : null}
                />
            </code>
        </div>
    );
}
