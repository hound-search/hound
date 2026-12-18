import type { CSSProperties } from "react";
import { CodeLine, type CodeLineData, type CodeLineProps } from "./CodeLine";
import styles from "./MatchBlock.module.css";

export type MatchBlockProps = Omit<CodeLineProps, "line"> & {
    /** One coalesced context block, in source order. */
    lines: readonly CodeLineData[];
};

export function MatchBlock({
    lines,
    repo,
    filename,
    revision,
    pattern,
}: MatchBlockProps) {
    if (lines.length === 0) return null;
    const digits = lines.reduce(
        (width, line) => Math.max(width, String(line.number).length),
        5
    );
    const style = {
        "--code-line-number-width": `${digits}ch`,
    } as CSSProperties;
    return (
        <div
            className={styles.block}
            style={style}
            role="region"
            aria-label={`${filename}, lines ${lines[0].number}–${
                lines[lines.length - 1].number
            }`}
            tabIndex={0}
        >
            {lines.map((line) => (
                <CodeLine
                    key={line.number}
                    line={line}
                    repo={repo}
                    filename={filename}
                    revision={revision}
                    pattern={pattern}
                />
            ))}
        </div>
    );
}
