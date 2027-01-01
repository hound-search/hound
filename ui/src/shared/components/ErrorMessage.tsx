import styles from "./ErrorMessage.module.css";

export type ErrorMessageProps = {
    message: string;
    onRetry?: () => void;
    retryLabel?: string;
};

export function ErrorMessage({
    message,
    onRetry,
    retryLabel = "Retry",
}: ErrorMessageProps) {
    return (
        <div className={styles.error}>
            <p className={styles.message} role="alert">
                {message}
            </p>
            {onRetry && (
                <button
                    type="button"
                    className={styles.action}
                    onClick={onRetry}
                >
                    {retryLabel}
                </button>
            )}
        </div>
    );
}
