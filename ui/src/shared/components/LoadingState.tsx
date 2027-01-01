import styles from "./LoadingState.module.css";

export type LoadingStateProps = {
    /** Use an empty string to keep the live region mounted between loads. */
    message: string;
};

export function LoadingState({ message }: LoadingStateProps) {
    return (
        <div className={styles.status} role="status" aria-atomic="true">
            {message && (
                <>
                    <span className={styles.spinner} aria-hidden="true" />
                    <span className={styles.message}>{message}</span>
                </>
            )}
        </div>
    );
}
