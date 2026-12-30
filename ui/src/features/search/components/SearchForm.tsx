import { useEffect, useId, useRef, useState } from "react";
import type { FormEvent, KeyboardEvent } from "react";
import type { Repo } from "../../../gen/hound_pb";
import { Icon } from "../../../shared/components/Icon";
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
    const includeRef = useRef<HTMLInputElement>(null);
    const focusInclude = useRef(false);
    const [form, setForm] = useState(() => restoreForm(initialDraft));
    if (form.initialDraft !== initialDraft) {
        setForm(restoreForm(initialDraft));
    }

    useEffect(() => {
        queryRef.current?.focus({ preventScroll: true });
    }, []);

    useEffect(() => {
        if (form.expanded && focusInclude.current) {
            focusInclude.current = false;
            includeRef.current?.focus();
        }
    }, [form.expanded]);

    function onQueryKeyDown(event: KeyboardEvent<HTMLInputElement>) {
        if (
            event.altKey ||
            event.ctrlKey ||
            event.metaKey ||
            event.shiftKey ||
            event.nativeEvent.isComposing
        )
            return;
        if (event.key === "ArrowDown") {
            event.preventDefault();
            if (form.expanded) {
                includeRef.current?.focus();
            } else {
                focusInclude.current = true;
                setForm((current) => ({ ...current, expanded: true }));
            }
        } else if (event.key === "ArrowUp" && form.expanded) {
            event.preventDefault();
            setForm((current) => ({ ...current, expanded: false }));
        }
    }

    function returnToQuery() {
        if (!hasAdvancedSearchOptions(form.draft)) {
            setForm((current) => ({ ...current, expanded: false }));
        }
        queryRef.current?.focus();
    }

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
            <label htmlFor={queryId} className={styles.label}>
                Search query
            </label>
            <div className={styles.queryRow}>
                <input
                    id={queryId}
                    ref={queryRef}
                    className={styles.query}
                    type="search"
                    name="q"
                    autoComplete="off"
                    spellCheck={false}
                    placeholder="Search by Regexp"
                    onKeyDown={onQueryKeyDown}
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
                    aria-label="Search"
                    title="Search"
                    disabled={repos === undefined}
                >
                    <Icon name="search" size={18} />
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
                includeRef={includeRef}
                onPathArrowUp={returnToQuery}
                onExpandedChange={(expanded) =>
                    setForm((current) => ({ ...current, expanded }))
                }
            />
        </form>
    );
}
