import { useId, useRef } from "react";
import type { Repo } from "../../../gen/hound_pb";
import { repositoryDisplayName } from "../../../shared/repositoryLinks";
import styles from "./RepositorySelect.module.css";

export type RepositorySelectProps = {
    repos: readonly Repo[];
    /** Selected repository identifiers. An empty selection means all repositories. */
    value: readonly string[];
    onChange: (value: string[]) => void;
};

export function RepositorySelect({
    repos,
    value,
    onChange,
}: RepositorySelectProps) {
    const id = useId();
    const hintId = `${id}-hint`;
    const selectRef = useRef<HTMLSelectElement>(null);

    return (
        <div className={styles.field}>
            <label htmlFor={id}>Repositories</label>
            <p id={hintId} className={styles.hint}>
                With no selection, the search includes all repositories.
            </p>
            <select
                id={id}
                ref={selectRef}
                name="repos"
                className={styles.select}
                aria-describedby={hintId}
                multiple
                size={Math.min(16, Math.max(2, repos.length))}
                value={value}
                disabled={repos.length === 0}
                onChange={(event) =>
                    onChange(
                        Array.from(
                            event.currentTarget.selectedOptions,
                            (option) => option.value
                        )
                    )
                }
            >
                {repos.map((repo) => (
                    <option key={repo.name} value={repo.name}>
                        {repositoryDisplayName(repo.name, repo)}
                    </option>
                ))}
            </select>
            <button
                className={styles.clear}
                type="button"
                disabled={value.length === 0 || repos.length === 0}
                onClick={() => {
                    // Keep focus on the field when the clear button becomes disabled.
                    selectRef.current?.focus();
                    onChange([]);
                }}
            >
                Clear repository selection
            </button>
        </div>
    );
}
