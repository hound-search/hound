export type AdvancedSearchOptions = {
    fileRegexp: string;
    excludeFileRegexp: string;
    ignoreCase: boolean;
    literalSearch: boolean;
    repos: string[];
};

/** Use when initializing or restoring a form, not on every draft edit. */
export function hasAdvancedSearchOptions(
    value: AdvancedSearchOptions
): boolean {
    return (
        value.fileRegexp.trim() !== "" ||
        value.excludeFileRegexp.trim() !== "" ||
        value.ignoreCase ||
        value.literalSearch ||
        value.repos.length > 0
    );
}
