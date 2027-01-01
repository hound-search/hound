import type { Exclusion, Repo } from "../../gen/hound_pb";
import { repositoryFileUrl } from "../../shared/repositoryLinks";
import styles from "./ExcludedFilesTable.module.css";

export type ExcludedFilesTableProps = {
    exclusions: readonly Exclusion[];
    repo?: Repo | null;
};

export function ExcludedFilesTable({
    exclusions,
    repo,
}: ExcludedFilesTableProps) {
    return (
        <table className={styles.table} aria-label="Excluded files">
            <thead>
                <tr>
                    <th scope="col">Filename</th>
                    <th scope="col">Reason</th>
                </tr>
            </thead>
            <tbody>
                {exclusions.map(({ filename, reason }) => {
                    const href = repositoryFileUrl(repo, filename);
                    return (
                        <tr key={filename}>
                            <th scope="row" className={styles.filename}>
                                {href ? (
                                    <a href={href}>{filename}</a>
                                ) : (
                                    filename
                                )}
                            </th>
                            <td>{reason}</td>
                        </tr>
                    );
                })}
            </tbody>
        </table>
    );
}
