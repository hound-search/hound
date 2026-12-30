import { useId, type KeyboardEvent, type Ref } from "react";
import type { Repo } from "../../../gen/hound_pb";
import { Icon } from "../../../shared/components/Icon";
import type { AdvancedSearchOptions } from "../advancedSearchOptions";
import { RepositorySelect } from "./RepositorySelect";
import styles from "./AdvancedSearchFields.module.css";

export type AdvancedSearchFieldsProps = {
    repos: readonly Repo[];
    value: AdvancedSearchOptions;
    onChange: (patch: Partial<AdvancedSearchOptions>) => void;
    expanded: boolean;
    includeRef?: Ref<HTMLInputElement>;
    onPathArrowUp?: () => void;
    onExpandedChange: (expanded: boolean) => void;
};

export function AdvancedSearchFields({
    repos,
    value,
    onChange,
    expanded,
    onExpandedChange,
    includeRef,
    onPathArrowUp,
}: AdvancedSearchFieldsProps) {
    const id = useId();
    const panelId = `${id}-fields`;
    const includeId = `${id}-include`;
    const excludeId = `${id}-exclude`;

    function onPathKeyDown(event: KeyboardEvent<HTMLInputElement>) {
        if (
            event.key === "ArrowUp" &&
            onPathArrowUp &&
            !event.altKey &&
            !event.ctrlKey &&
            !event.metaKey &&
            !event.shiftKey &&
            !event.nativeEvent.isComposing
        ) {
            event.preventDefault();
            onPathArrowUp();
        }
    }

    return (
        <div className={styles.advanced}>
            <button
                type="button"
                className={styles.toggle}
                aria-label="Advanced search"
                title={expanded ? "Hide advanced search" : undefined}
                aria-expanded={expanded}
                aria-controls={panelId}
                onClick={() => onExpandedChange(!expanded)}
            >
                {expanded ? (
                    <Icon name="up" size={14} />
                ) : (
                    "Advanced: ignore case, filter by path, stuff like that."
                )}
            </button>
            <div id={panelId} className={styles.panel} hidden={!expanded}>
                <div className={styles.pathField}>
                    <label htmlFor={includeId}>File Path</label>
                    <input
                        id={includeId}
                        ref={includeRef}
                        aria-label="Include file paths (regex)"
                        placeholder="regexp"
                        onKeyDown={onPathKeyDown}
                        name="files"
                        className={styles.pathInput}
                        type="text"
                        value={value.fileRegexp}
                        onChange={(event) =>
                            onChange({ fileRegexp: event.currentTarget.value })
                        }
                    />
                </div>
                <div className={styles.pathField}>
                    <label htmlFor={excludeId}>Exclude File Path</label>
                    <input
                        id={excludeId}
                        aria-label="Exclude file paths (regex)"
                        placeholder="regexp"
                        onKeyDown={onPathKeyDown}
                        name="excludeFiles"
                        className={styles.pathInput}
                        type="text"
                        value={value.excludeFileRegexp}
                        onChange={(event) =>
                            onChange({
                                excludeFileRegexp: event.currentTarget.value,
                            })
                        }
                    />
                </div>
                <label className={styles.checkbox}>
                    Ignore case
                    <input
                        type="checkbox"
                        checked={value.ignoreCase}
                        onChange={(event) =>
                            onChange({
                                ignoreCase: event.currentTarget.checked,
                            })
                        }
                    />
                </label>
                <label className={styles.checkbox}>
                    Use string literally
                    <input
                        type="checkbox"
                        checked={value.literalSearch}
                        onChange={(event) =>
                            onChange({
                                literalSearch: event.currentTarget.checked,
                            })
                        }
                    />
                </label>
                <RepositorySelect
                    repos={repos}
                    value={value.repos}
                    onChange={(selected) => onChange({ repos: selected })}
                />
            </div>
        </div>
    );
}
