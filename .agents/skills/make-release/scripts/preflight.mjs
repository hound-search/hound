import { spawnSync } from "node:child_process";
import { pathToFileURL } from "node:url";

const repo = "hound-search/hound";
const stable = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/;
const shaPattern = /^[0-9a-f]{40}$/;
const bumps = ["major", "minor", "patch"];

function versionOf(tag) {
    if (tag.startsWith("v") && stable.test(tag.slice(1))) return tag.slice(1);
}

function parts(version) {
    return version.split(".").map(BigInt);
}

function compare(a, b) {
    const left = parts(a);
    const right = parts(b);
    for (let i = 0; i < left.length; i++) {
        if (left[i] !== right[i]) return left[i] > right[i] ? 1 : -1;
    }
    return 0;
}

function resolve(intent, baseline) {
    const bump = bumps.indexOf(intent);
    if (bump < 0) return intent.replace(/^v/, "");
    return parts(baseline)
        .map((value, i) => (i < bump ? value : i === bump ? value + 1n : 0n))
        .join(".");
}

export function parseArgs([mode, intent, baseline, approvedSha, ...extra]) {
    switch (mode) {
        case "draft":
            if (!intent || baseline !== undefined) {
                throw new Error(
                    "Specify one version (X.Y.Z) or one bump (major, minor, patch)."
                );
            }
            if (
                !bumps.includes(intent) &&
                !stable.test(intent.replace(/^v/, ""))
            ) {
                throw new Error(
                    "Use a stable X.Y.Z version without leading zeros."
                );
            }
            break;
        case "ship":
        case "resume":
            if (
                !intent ||
                !stable.test(intent) ||
                !baseline ||
                !versionOf(baseline) ||
                !approvedSha ||
                !shaPattern.test(approvedSha) ||
                extra.length
            ) {
                throw new Error(
                    `Usage: preflight.mjs ${mode} X.Y.Z BASELINE_TAG APPROVED_SHA`
                );
            }
            break;
        default:
            throw new Error(
                "Usage: preflight.mjs draft VERSION_OR_BUMP | (ship|resume) X.Y.Z BASELINE_TAG APPROVED_SHA"
            );
    }
    return { mode, intent, baseline, approvedSha };
}

export function planRelease(request, state) {
    const { mode, intent, approvedSha } = request;
    const versionTags = [...state.refs.keys()]
        .filter((ref) => ref.startsWith("refs/tags/"))
        .map((ref) => ref.slice("refs/tags/".length))
        .filter(
            (tag) =>
                versionOf(tag) && !(mode === "resume" && tag === `v${intent}`)
        )
        .sort((a, b) => compare(versionOf(b), versionOf(a)));
    const baseline = versionTags[0];
    const baselineVersion = baseline && versionOf(baseline);
    const version =
        mode === "draft" && baselineVersion
            ? resolve(intent, baselineVersion)
            : intent;
    const tag = `v${version}`;
    const ref = `refs/tags/${tag}`;
    const main = state.refs.get("refs/heads/main");
    const remoteTag = state.refs.get(`${ref}^{}`) ?? state.refs.get(ref);
    const localTag = state.localTag(ref);
    const matches = state.releases.filter(
        (release) => release.tag_name === tag
    );
    const commit = approvedSha ?? main;
    const file = `RELEASE-${version}.md`;

    if (mode === "resume") {
        if (
            (remoteTag && remoteTag !== approvedSha) ||
            (localTag && localTag !== approvedSha)
        ) {
            throw new Error(
                `${tag} already points to a commit other than ${approvedSha}.`
            );
        }
        if (matches.length) {
            const [release] = matches;
            if (
                matches.length !== 1 ||
                remoteTag !== approvedSha ||
                release.draft ||
                release.prerelease ||
                release.name !== version ||
                !release.html_url
            ) {
                throw new Error(
                    `A conflicting GitHub release already uses ${tag}.`
                );
            }
            return {
                version,
                tag,
                baseline: request.baseline,
                commit,
                file,
                next: "complete",
                url: release.html_url,
            };
        }
    } else if (localTag || remoteTag || matches.length) {
        throw new Error(
            `${tag} already exists locally, remotely, or as a GitHub release.`
        );
    }

    if (!baseline) throw new Error("No stable baseline tag exists on origin.");
    if (!main) throw new Error("Could not resolve origin/main.");
    if (compare(version, baselineVersion) <= 0) {
        throw new Error(`${version} must be newer than ${baselineVersion}.`);
    }
    for (const release of state.releases) {
        const released = versionOf(release.tag_name);
        if (
            !release.draft &&
            !release.prerelease &&
            released &&
            compare(released, version) >= 0
        ) {
            throw new Error(
                `GitHub already has a stable release at ${release.tag_name}.`
            );
        }
    }
    if (mode !== "draft" && baseline !== request.baseline) {
        throw new Error(
            `The release baseline changed from ${request.baseline} to ${baseline}.`
        );
    }
    if (mode === "ship" && main !== approvedSha) {
        throw new Error(
            "origin/main changed after review. Draft and approve notes for the new commit."
        );
    }
    const baselineRef = `refs/tags/${baseline}`;
    const baselineCommit =
        state.refs.get(`${baselineRef}^{}`) ?? state.refs.get(baselineRef);
    if (
        !state.isAncestor(baselineCommit, commit) ||
        (mode === "resume" && !state.isAncestor(commit, main))
    ) {
        throw new Error(
            "The baseline, target commit, and origin/main are not in release order."
        );
    }

    const next =
        mode === "draft"
            ? "draft"
            : remoteTag
            ? "publish"
            : localTag
            ? "push"
            : "tag";
    return { version, tag, baseline, commit, file, next };
}

function command(program, args, allowOne = false) {
    const result = spawnSync(program, args, {
        encoding: "utf8",
        maxBuffer: 16 * 1024 * 1024,
    });
    if (result.error) throw result.error;
    if (allowOne && result.status === 1) return null;
    if (result.status !== 0) {
        throw new Error(
            `${program} ${args[0]} failed: ${
                result.stderr.trim() || result.signal || result.status
            }`
        );
    }
    return result.stdout.trimEnd();
}

function loadState() {
    const git = (args, allowOne) => command("git", args, allowOne);
    const origin =
        /^(?:https:\/\/github\.com\/|ssh:\/\/git@github\.com\/|git@github\.com:)hound-search\/hound(?:\.git)?\/?$/i;
    for (const flags of [["--all"], ["--push", "--all"]]) {
        const urls = git(["remote", "get-url", ...flags, "origin"]).split("\n");
        if (urls.length !== 1 || !origin.test(urls[0])) {
            throw new Error(
                `Expected a single origin URL for ${repo} for both fetch and push.`
            );
        }
    }
    const refs = new Map();
    const listing = git([
        "ls-remote",
        "origin",
        "refs/heads/main",
        "refs/tags/v*",
    ]);
    for (const line of listing ? listing.split("\n") : []) {
        const [sha, ref, extra] = line.split("\t");
        if (!shaPattern.test(sha) || !ref || extra !== undefined) {
            throw new Error("Unexpected response while listing remote refs.");
        }
        refs.set(ref, sha);
    }
    const pages = JSON.parse(
        command("gh", [
            "api",
            "--hostname",
            "github.com",
            "--paginate",
            "--slurp",
            `repos/${repo}/releases`,
        ])
    );
    if (
        !Array.isArray(pages) ||
        pages.length === 0 ||
        !pages.every(
            (page) =>
                Array.isArray(page) &&
                page.every(
                    (release) =>
                        typeof release?.tag_name === "string" &&
                        typeof release.draft === "boolean" &&
                        typeof release.prerelease === "boolean"
                )
        )
    ) {
        throw new Error("Unexpected response while listing GitHub releases.");
    }
    return {
        refs,
        releases: pages.flat(),
        localTag(ref) {
            if (git(["show-ref", "--verify", "--quiet", ref], true) === null)
                return;
            return git(["rev-parse", "--verify", `${ref}^{commit}`]);
        },
        isAncestor(ancestor, descendant) {
            for (const sha of [ancestor, descendant]) {
                if (git(["cat-file", "-t", sha]) !== "commit") {
                    throw new Error(
                        `${sha} is not a commit. Fetch origin/main and tags before retrying.`
                    );
                }
            }
            return (
                git(
                    ["merge-base", "--is-ancestor", ancestor, descendant],
                    true
                ) !== null
            );
        },
    };
}

if (
    process.argv[1] &&
    import.meta.url === pathToFileURL(process.argv[1]).href
) {
    try {
        const request = parseArgs(process.argv.slice(2));
        console.log(JSON.stringify(planRelease(request, loadState())));
    } catch (error) {
        console.error(`Release preflight: ${error.message}`);
        process.exitCode = 1;
    }
}
