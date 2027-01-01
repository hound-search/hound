import { Icon } from "../../../shared/components/Icon";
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
                onClick={onCollapseAll}
            >
                <Icon name="up" size={13} /> Collapse all
            </button>
            <button
                type="button"
                className={styles.action}
                onClick={onExpandAll}
            >
                <Icon name="down" size={13} /> Expand all
            </button>
        </div>
    );
}
