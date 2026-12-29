import { useId } from "react";
import type { Repo } from "../../../gen/hound_pb";
import type { AdvancedSearchOptions } from "../advancedSearchOptions";
import { RepositorySelect } from "./RepositorySelect";
import styles from "./AdvancedSearchFields.module.css";

export type AdvancedSearchFieldsProps = {
    repos: readonly Repo[];
    value: AdvancedSearchOptions;
    onChange: (patch: Partial<AdvancedSearchOptions>) => void;
    expanded: boolean;
    onExpandedChange: (expanded: boolean) => void;
};

export function AdvancedSearchFields({
    repos,
    value,
    onChange,
    expanded,
    onExpandedChange,
}: AdvancedSearchFieldsProps) {
    const id = useId();
    const panelId = `${id}-fields`;
    const includeId = `${id}-include`;
    const excludeId = `${id}-exclude`;

    return (
        <div className={styles.advanced}>
            <button
                type="button"
                className={styles.toggle}
                aria-expanded={expanded}
                aria-controls={panelId}
                onClick={() => onExpandedChange(!expanded)}
            >
                Advanced search
            </button>
            <div id={panelId} className={styles.panel} hidden={!expanded}>
                <div className={styles.pathField}>
                    <label htmlFor={includeId}>
                        Include file paths (regex)
                    </label>
                    <input
                        id={includeId}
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
                    <label htmlFor={excludeId}>
                        Exclude file paths (regex)
                    </label>
                    <input
                        id={excludeId}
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
                    <input
                        type="checkbox"
                        checked={value.ignoreCase}
                        onChange={(event) =>
                            onChange({
                                ignoreCase: event.currentTarget.checked,
                            })
                        }
                    />
                    Ignore case
                </label>
                <label className={styles.checkbox}>
                    <input
                        type="checkbox"
                        checked={value.literalSearch}
                        onChange={(event) =>
                            onChange({
                                literalSearch: event.currentTarget.checked,
                            })
                        }
                    />
                    Literal search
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
