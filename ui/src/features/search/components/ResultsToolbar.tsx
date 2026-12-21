import styles from "./ResultsToolbar.module.css";

export type ResultsToolbarProps = {
    onExpandAll: () => void;
    onCollapseAll: () => void;
};

export function ResultsToolbar({
    onExpandAll,
    onCollapseAll,
}: ResultsToolbarProps) {
    return (
        <div
            className={styles.toolbar}
            role="group"
            aria-label="Search result expansion"
        >
            <button
                type="button"
                className={styles.action}
                onClick={onExpandAll}
            >
                Expand all
            </button>
            <button
                type="button"
                className={styles.action}
                onClick={onCollapseAll}
            >
                Collapse all
            </button>
        </div>
    );
}
