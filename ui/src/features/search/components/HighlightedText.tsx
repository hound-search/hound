import { segmentHighlights } from "../highlighting";
import styles from "./HighlightedText.module.css";

export type HighlightedTextProps = {
    text: string;
    /** Compile from the submitted request; pass null for context lines. */
    pattern: RegExp | null;
};

export function HighlightedText({ text, pattern }: HighlightedTextProps) {
    return (
        <span className={styles.text}>
            {segmentHighlights(text, pattern).map((segment, index) =>
                segment.isMatch ? (
                    <mark className={styles.match} key={index}>
                        {segment.text}
                    </mark>
                ) : (
                    segment.text
                )
            )}
        </span>
    );
}
