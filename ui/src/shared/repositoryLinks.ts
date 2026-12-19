import type { Repo } from "../gen/hound_pb";

function expand(template: string, values: Record<string, string>): string {
    return template.replace(
        /\{([^{}]+)\}/g,
        (token, name: string) => values[name] ?? token
    );
}

/** Return no link when metadata is incomplete. Template values retain legacy encoding. */
export function repositoryFileUrl(
    repo: Repo | null | undefined,
    filename: string,
    line?: number,
    revision?: string
): string | undefined {
    if (!repo?.url || !repo.urlPattern?.baseUrl) return undefined;
    let url = repo.url.replace(/\.git$/, "");
    let path = filename;
    let anchor = line
        ? expand(repo.urlPattern.anchor, {
              line: String(line),
              filename: filename.slice(filename.lastIndexOf("/") + 1),
          })
        : "";
    if (/\.wiki$/.test(url)) {
        url = url.replace(/\.wiki$/, "/wiki");
        path = path.replace(/\.md$/, "");
        anchor = "";
    }
    let hostname = "",
        port = "",
        project = "",
        repoName = "";
    const ssh = /(git|hg)@(.*?)(:[0-9]+)?(:|\/)(.*)(\/)(.*)/.exec(url);
    if (ssh) {
        hostname = `//${ssh[2]}`;
        port = ssh[3] ?? "";
        project = ssh[5];
        repoName = ssh[7];
        url = `${hostname}${port}/${project}/${repoName}`;
    }
    const result = expand(repo.urlPattern.baseUrl, {
        url,
        hostname,
        port,
        project,
        repo: repoName,
        path,
        rev: revision ?? "",
        anchor,
    });
    // Only web destinations are usable source links, including relative templates.
    if (!result || /\{[^{}]+\}/.test(result)) return undefined;
    // Browsers ignore ASCII controls in URL schemes; reject disguised unsafe schemes too.
    // eslint-disable-next-line no-control-regex
    const compact = result.replace(/[\u0000-\u0020]/g, "");
    if (/^[a-z][a-z0-9+.-]*:/i.test(compact) && !/^https?:/i.test(compact))
        return undefined;
    return result;
}
