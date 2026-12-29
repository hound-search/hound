import { useEffect, useId, useRef, useState } from "react";
import type { FormEvent } from "react";
import type { Repo } from "../../../gen/hound_pb";
import { hasAdvancedSearchOptions } from "../advancedSearchOptions";
import { normalizeSearchDraft, type SearchDraft } from "../searchParams";
import { AdvancedSearchFields } from "./AdvancedSearchFields";
import styles from "./SearchForm.module.css";

export type SearchFormProps = {
    /** Keep this snapshot stable unless intentionally restoring the form. */
    initialDraft: SearchDraft;
    /** Undefined until configuration is available. */
    repos?: readonly Repo[];
    /** An empty normalized query means clear the search without an RPC. */
    onSubmit: (draft: SearchDraft) => void;
};

function restoreForm(initialDraft: SearchDraft) {
    return {
        initialDraft,
        draft: initialDraft,
        expanded: hasAdvancedSearchOptions(initialDraft),
    };
}

export function SearchForm({ initialDraft, repos, onSubmit }: SearchFormProps) {
    const queryId = useId();
    const queryRef = useRef<HTMLInputElement>(null);
    const [form, setForm] = useState(() => restoreForm(initialDraft));
    if (form.initialDraft !== initialDraft) {
        setForm(restoreForm(initialDraft));
    }

    useEffect(() => {
        queryRef.current?.focus({ preventScroll: true });
    }, []);

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (repos === undefined) return;
        onSubmit(
            normalizeSearchDraft(
                form.draft,
                repos.map((repo) => repo.name)
            )
        );
    }

    return (
        <form role="search" className={styles.form} onSubmit={submit}>
            <label htmlFor={queryId}>Search query</label>
            <div className={styles.queryRow}>
                <input
                    id={queryId}
                    ref={queryRef}
                    className={styles.query}
                    type="search"
                    name="q"
                    autoComplete="off"
                    spellCheck={false}
                    value={form.draft.query}
                    onChange={(event) => {
                        const query = event.currentTarget.value;
                        setForm((current) => ({
                            ...current,
                            draft: { ...current.draft, query },
                        }));
                    }}
                />
                <button
                    className={styles.submit}
                    type="submit"
                    disabled={repos === undefined}
                >
                    Search
                </button>
            </div>
            <AdvancedSearchFields
                repos={repos ?? []}
                value={form.draft}
                onChange={(patch) =>
                    setForm((current) => ({
                        ...current,
                        draft: { ...current.draft, ...patch },
                    }))
                }
                expanded={form.expanded}
                onExpandedChange={(expanded) =>
                    setForm((current) => ({ ...current, expanded }))
                }
            />
        </form>
    );
}
