export function EscapeRegExp(regexp) {
    return regexp.replace(/[-[\]{}()*+!<=:?.\/\\^$|#\s,]/g, "\\$&");
}

/**
 * Build a JavaScript RegExp for highlighting matches of a query that the server
 * evaluates with Go's regexp syntax.
 *
 * Go allows flags to be set for the rest of the pattern with a leading group
 * such as (?i) or (?is). JavaScript has no such syntax, so leading flag groups
 * are converted into RegExp flags. If the pattern still cannot be compiled by
 * JavaScript, a RegExp that never matches is returned so that results can
 * still be rendered (without highlighting).
 */
export function ToJSRegExp(pattern, flags) {
    const [prefix] = pattern.match(/^(?:\(\?[ims]+\))*/);
    const inlineFlags = prefix.replace(/[^ims]/g, "");
    const jsFlags = [...new Set(flags + inlineFlags)].join("");
    try {
        return new RegExp(pattern.slice(prefix.length), jsFlags);
    } catch (e) {
        return new RegExp("(?!)", jsFlags);
    }
}

export function ExpandVars(template, values) {
    for (var name in values) {
        template = template.replace("{" + name + "}", values[name]);
    }
    return template;
}

// Normalize a repos filter from URL params (a comma-separated string) or
// from component state (an array) into a list of repo names. An empty
// filter and "*" both mean "search all repos", i.e. no filter.
export function ReposFromParam(repos) {
    if (!repos) {
        return [];
    }
    var list = Array.isArray(repos) ? repos : repos.split(",");
    return list.filter(function (repo) {
        return repo && repo !== "*";
    });
}

// Wildcard filters such as "project/subproject/*" have no matching option in
// the repo picker, so keep them as-is instead of dropping them as unknown.
export function ValidRepos(repos, allRepos) {
    var seen = {};
    return repos.filter(function (repo) {
        if (seen[repo]) {
            return false;
        }
        seen[repo] = true;
        return repo.indexOf("*") >= 0 || allRepos[repo] != null;
    });
}

export function SelectedValues(options) {
    var values = [];
    for (var i = 0; i < options.length; i++) {
        if (options[i].selected) {
            values.push(options[i].value);
        }
    }
    return values;
}

export function UrlParts(repo, path, line, rev) {
    var url = repo.url.replace(/\.git$/, ""),
        pattern = repo["url-pattern"],
        hostname = "",
        project = "",
        repoName = "",
        path = path || "",
        port = "",
        filename = path.substring(path.lastIndexOf("/") + 1),
        anchor = line
            ? ExpandVars(pattern.anchor, { line: line, filename: filename })
            : "";

    // Determine if the URL passed is a GitHub wiki
    var wikiUrl = /\.wiki$/.exec(url);
    if (wikiUrl) {
        url = url.replace(/\.wiki/, "/wiki");
        path = path.replace(/\.md$/, "");
        anchor = ""; // wikis do not support direct line linking
    }

    // Hacky solution to fix _some more_ of the 404's when using SSH style URLs.
    // This works for both github style URLs (git@github.com:username/Foo.git) and
    // bitbucket style URLs (ssh://hg@bitbucket.org/username/Foo).

    // Regex explained: Match either `git` or `hg` followed by an `@`.
    // Next, slurp up the hostname by reading until either a `:` or `/` is found.
    // If a port is specified, slurp that up too. Finally, grab the project and
    // repo names.
    var sshParts = /(git|hg)@(.*?)(:[0-9]+)?(:|\/)(.*)(\/)(.*)/.exec(url);
    if (sshParts) {
        hostname = "//" + sshParts[2];
        project = sshParts[5];
        repoName = sshParts[7];
        // Port is omitted in most cases. Bitbucket Server is special:
        // ssh://git@bitbucket.atlassian.com:7999/ATLASSIAN/jira.git
        if (sshParts[3]) {
            port = sshParts[3];
        }
        url = hostname + port + "/" + project + "/" + repoName;
    }

    return {
        url: url,
        hostname: hostname,
        port: port,
        project: project,
        repo: repoName,
        path: path,
        rev: rev,
        anchor: anchor,
    };
}

export function UrlToRepo(repo, path, line, rev) {
    var urlParts = UrlParts(repo, path, line, rev),
        pattern = repo["url-pattern"];

    // I'm sure there is a nicer React/jsx way to do this:
    return ExpandVars(pattern["base-url"], urlParts);
}
