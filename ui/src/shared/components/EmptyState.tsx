import styles from "./EmptyState.module.css";

export type EmptyStateProps = {
    message: string;
};

export function EmptyState({ message }: EmptyStateProps) {
    return <p className={styles.message}>{message}</p>;
}
