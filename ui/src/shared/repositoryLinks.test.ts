import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { RepoSchema } from "../gen/hound_pb";
import { repositoryDisplayName, repositoryFileUrl } from "./repositoryLinks";

const repo = (
    url: string,
    baseUrl = "{url}/blob/{rev}/{path}{anchor}",
    anchor = "#L{line}"
) => create(RepoSchema, { url, urlPattern: { baseUrl, anchor } });

it("prefers configured labels and falls back to the repository identifier without a usable path", () => {
    expect(
        repositoryDisplayName("id", {
            ...repo("https://host/owner/project.git"),
            displayName: "My Project",
        })
    ).toBe("My Project");
    expect(repositoryDisplayName("id")).toBe("id");
    expect(repositoryDisplayName("id", repo("https://host/"))).toBe("id");
    expect(repositoryDisplayName("id", repo("local.git"))).toBe("id");
});

it.each([
    "https://host/owner/project.git",
    "https://host/group/owner/project.git/?source=config",
    "git@host:owner/project.git",
    "ssh://git@host:7999/owner/project.git",
])("derives a label from %s without a source-link template", (url) => {
    expect(repositoryDisplayName("id", create(RepoSchema, { url }))).toBe(
        "owner / project"
    );
});

it("builds revision-specific HTTPS file and line links", () => {
    const metadata = repo("https://github.com/org/project.git");
    expect(repositoryFileUrl(metadata, "src/file.ts", 12, "abc123")).toBe(
        "https://github.com/org/project/blob/abc123/src/file.ts#L12"
    );
    expect(repositoryFileUrl(metadata, "src/file.ts", undefined, "main")).toBe(
        "https://github.com/org/project/blob/main/src/file.ts"
    );
});

it("requires a revision only when the file URL template uses it", () => {
    const metadata = repo("https://github.com/org/project.git");
    expect(repositoryFileUrl(metadata, "src/file.ts")).toBeUndefined();
    expect(
        repositoryFileUrl(metadata, "src/file.ts", undefined, "")
    ).toBeUndefined();
    expect(
        repositoryFileUrl(
            repo(metadata.url, "{url}/raw/main/{path}{anchor}"),
            "src/file.ts"
        )
    ).toBe("https://github.com/org/project/raw/main/src/file.ts");
});

it.each([
    ["git@github.com:org/project.git", "//github.com/org/project"],
    ["ssh://hg@bitbucket.org/org/project", "//bitbucket.org/org/project"],
    [
        "ssh://git@bitbucket.internal.com:7999/org/project.git",
        "//bitbucket.internal.com:7999/org/project",
    ],
])("normalizes legacy SSH URL %s", (url, root) => {
    expect(repositoryFileUrl(repo(url), "a", 3, "rev")).toBe(
        `${root}/blob/rev/a#L3`
    );
});

it("expands custom SSH parts and filename anchors", () => {
    const metadata = repo(
        "ssh://git@host:7999/ORG/project.git",
        "https:{hostname}{port}/{project}/{repo}/{rev}/{path}{anchor}",
        "#{filename}-{line}"
    );
    expect(repositoryFileUrl(metadata, "src/a.ts", 7, "commit")).toBe(
        "https://host:7999/ORG/project/commit/src/a.ts#a.ts-7"
    );
});

it("transforms wiki paths and omits line anchors", () => {
    expect(
        repositoryFileUrl(
            repo("git@github.com:org/project.wiki.git", "{url}/{path}{anchor}"),
            "Home.md",
            4,
            "rev"
        )
    ).toBe("//github.com/org/project/wiki/Home");
});

it("handles repeated variables and literal replacement characters", () => {
    expect(
        repositoryFileUrl(
            repo("https://host/repo", "{url}/{path}/{path}"),
            "$&.ts"
        )
    ).toBe("https://host/repo/$&.ts/$&.ts");
});

it("does not invent links for missing or unusable metadata", () => {
    expect(repositoryFileUrl(undefined, "a", 1)).toBeUndefined();
    expect(
        repositoryFileUrl(create(RepoSchema, { url: "https://host/repo" }), "a")
    ).toBeUndefined();
    expect(
        repositoryFileUrl(repo("https://host/repo", "javascript:alert(1)"), "a")
    ).toBeUndefined();
    expect(
        repositoryFileUrl(repo("https://host/repo", "{missing}"), "a")
    ).toBeUndefined();
});
