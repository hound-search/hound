import type { Repo } from "../gen/hound_pb";

/** Prefer the configured label, then the last two path segments of the remote. */
export function repositoryDisplayName(
    name: string,
    repo?: Repo | null
): string {
    if (repo?.displayName) return repo.displayName;
    const url = repo?.url.trim();
    if (!url?.includes("/")) return name;

    let path = url;
    if (url.includes("://") || url.startsWith("//")) {
        try {
            path = new URL(url.startsWith("//") ? `https:${url}` : url)
                .pathname;
        } catch {
            return name;
        }
    } else {
        // SCP-style remotes have no URL scheme (e.g. git@host:owner/repo.git).
        path = url.replace(/^[^/@]+@[^/:]+:/, "");
    }
    const parts = path.split("/").filter(Boolean);
    const project = parts.pop()?.replace(/\.git$/, "");
    const owner = parts.pop();
    if (!project) return name;
    return owner ? `${owner} / ${project}` : project;
}

function expand(
    template: string,
    values: Record<string, string | undefined>
): string {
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
        // Exclusions (among other callers) have no indexed revision. Leave
        // {rev} unresolved so a template that requires it produces no link.
        rev: revision || undefined,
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
