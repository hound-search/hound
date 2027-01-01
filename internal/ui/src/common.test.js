import {
    EscapeRegExp,
    ExpandVars,
    ReposFromParam,
    SelectedValues,
    ToJSRegExp,
    UrlToRepo,
    UrlParts,
    ValidRepos,
} from "./common";

describe("EscapeRegExp", () => {
    const testRegs = [
        ["Some test regexes", ["Some patterns that should not match"]],
        ["ab+c", ["abc"]],
        ["^d+$", ["1", "123", "abc"]],
        ["./...", ["a/abc"]],
        ["w+", []],
        ["\r\n|\r|\n", []],
        ["^[a-z]+[[0-9]+]$", []],
        ["/[-[]{}()*+!<=:?./\\^$|#s,]", ["/[-[]{}()*!<=:?./\\^$|#s,]"]],
        ["^([a-zA-Z0-9._%-]+@[a-zA-Z0-9.-]+.[a-zA-Z]{2,6})*$", []],
        ["(H..).(o..)", []],
        ["^[a-zA-Z0-9 ]*$", []],
    ];

    test.each(testRegs)(
        "EscapeRegExp(%s) returns the RegExp matching the input",
        (regexp, shouldFail) => {
            const re = new RegExp(EscapeRegExp(regexp));
            expect(re.test(regexp)).toBe(true);
            shouldFail.forEach((failCase) => {
                expect(re.test(failCase)).toBe(false);
            });
        }
    );
});

describe("ToJSRegExp", () => {
    test("compiles plain patterns with the given flags", () => {
        const re = ToJSRegExp("Pay.ents", "g");
        expect(re.source).toBe("Pay.ents");
        expect(re.flags).toBe("g");
        expect(re.test("Payments")).toBe(true);
    });

    test("converts a leading Go (?i) flag group into a RegExp flag", () => {
        const re = ToJSRegExp("(?i)Payments", "g");
        expect(re.source).toBe("Payments");
        expect(re.flags).toBe("gi");
        expect(re.test("PAYMENTS")).toBe(true);
    });

    test("converts multiple leading Go flag groups", () => {
        const re = ToJSRegExp("(?i)(?ms)a.b", "ig");
        expect(re.source).toBe("a.b");
        expect(re.flags).toBe("gims");
        expect(re.test("A\nB")).toBe(true);
    });

    test("returns a RegExp that never matches for unsupported syntax", () => {
        const re = ToJSRegExp("foo(?U)bar", "g");
        expect(re.flags).toBe("g");
        expect(re.exec("foobar")).toBeNull();
        expect(re.exec("")).toBeNull();
    });
});

describe("ExpandVars", () => {
    test("Replaces template variables with their values", () => {
        const template = "I am trying to {verb} my {noun}";
        const values = { verb: "wash", noun: "dishes" };
        expect(ExpandVars(template, values)).toBe(
            "I am trying to wash my dishes"
        );
    });

    test("Doesn't replace unlisted variables", () => {
        const template = "Get the {expletive} out of my {noun}";
        const values1 = { noun: "stamp collection" };

        expect(ExpandVars(template, values1)).toBe(
            "Get the {expletive} out of my stamp collection"
        );
        expect(ExpandVars(template, {})).toBe(template);
    });
});

describe("ReposFromParam", () => {
    test("keeps a single repo filter from a direct link or a reloaded URL", () => {
        expect(ReposFromParam("my-repo")).toEqual(["my-repo"]);
    });

    test("keeps a comma-separated repo filter", () => {
        expect(ReposFromParam("repo-a,repo-b")).toEqual(["repo-a", "repo-b"]);
    });

    test("treats an empty filter as no filter", () => {
        expect(ReposFromParam("")).toEqual([]);
        expect(ReposFromParam(undefined)).toEqual([]);
        expect(ReposFromParam(null)).toEqual([]);
    });

    test('treats "*" (search all repos) as no filter', () => {
        expect(ReposFromParam("*")).toEqual([]);
        expect(ReposFromParam(["*"])).toEqual([]);
    });

    test("accepts a list of repos from component state", () => {
        expect(ReposFromParam(["my-repo"])).toEqual(["my-repo"]);
        expect(ReposFromParam([])).toEqual([]);
        expect(ReposFromParam(["repo-a", ""])).toEqual(["repo-a"]);
    });
});

describe("ValidRepos", () => {
    const allRepos = {
        "project/repo1": {},
        "project/subproject/repo2": {},
        "project/subproject/repo3": {},
    };

    test("keeps filters that name a configured repo", () => {
        expect(ValidRepos(["project/repo1"], allRepos)).toEqual(["project/repo1"]);
    });

    test("drops filters that name no configured repo", () => {
        expect(ValidRepos(["missing"], allRepos)).toEqual([]);
    });

    test("keeps wildcard subgroup filters", () => {
        expect(ValidRepos(["project/subproject/*"], allRepos)).toEqual([
            "project/subproject/*",
        ]);
        expect(ValidRepos(["*/repo2", "project/*"], allRepos)).toEqual([
            "*/repo2",
            "project/*",
        ]);
    });

    test("removes duplicate filters", () => {
        expect(
            ValidRepos(["project/repo1", "project/repo1", "project/subproject/*", "project/subproject/*"], allRepos)
        ).toEqual(["project/repo1", "project/subproject/*"]);
    });
});

describe("SelectedValues", () => {
    test("returns the values of the selected options", () => {
        const options = [
            { value: "repo-a", selected: false },
            { value: "my-repo", selected: true },
            { value: "repo-b", selected: true },
        ];
        expect(SelectedValues(options)).toEqual(["my-repo", "repo-b"]);
    });

    test("returns an empty list when nothing is selected", () => {
        const options = [
            { value: "repo-a", selected: false },
            { value: "repo-b", selected: false },
        ];
        expect(SelectedValues(options)).toEqual([]);
        expect(SelectedValues([])).toEqual([]);
    });
});

describe("UrlParts", () => {
    test("Generate parts from repo with default values", () => {
        const repo = {
            url: "https://www.github.com/YourOrganization/RepoOne.git",
            "url-pattern": {
                anchor: "#L{line}",
            },
        };
        const path = "test.txt";
        const line = null;
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                url: "https://www.github.com/YourOrganization/RepoOne",
                rev: rev,
                path: path,
                anchor: "",
            })
        );
    });

    test("Generate parts from repo with default values and line", () => {
        const repo = {
            url: "https://www.github.com/YourOrganization/RepoOne.git",
            "url-pattern": {
                anchor: "#L{line}",
            },
        };
        const path = "test.txt";
        const line = "12";
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                url: "https://www.github.com/YourOrganization/RepoOne",
                rev: rev,
                path: path,
                anchor: "#L" + line,
            })
        );
    });

    test("Generate parts for ssh style repo with default values", () => {
        const repo = {
            url: "git@github.com:YourOrganization/RepoOne.git",
            "url-pattern": {
                anchor: "#L{line}",
            },
        };
        const path = "test.txt";
        const line = null;
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                url: "//github.com/YourOrganization/RepoOne",
                rev: rev,
                path: path,
                anchor: "",
            })
        );
    });

    test("Generate parts for ssh bitbucket mercurial style repo", () => {
        const repo = {
            url: "ssh://hg@bitbucket.org/YourOrganization/RepoOne",
            "url-pattern": {
                anchor: "#{filename}-{line}",
            },
        };
        const path = "test.txt";
        const line = null;
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                url: "//bitbucket.org/YourOrganization/RepoOne",
                path: path,
                anchor: "",
            })
        );
    });

    test("Generate parts for ssh bitbucket style repo with port", () => {
        const repo = {
            url: "ssh://git@bitbucket.org:7999/YourOrganization/RepoOne",
            "url-pattern": {
                anchor: "#{filename}-{line}",
            },
        };
        const path = "test.txt";
        const line = null;
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                url: "//bitbucket.org:7999/YourOrganization/RepoOne",
                path: path,
                anchor: "",
            })
        );
    });

    test("Generate parts for ssh bitbucket server style repo", () => {
        const repo = {
            url: "ssh://git@bitbucket.internal.com:7999/YourOrganization/RepoOne",
            "url-pattern": {
                anchor: "#{line}",
            },
        };
        const path = "test.txt";
        const line = 10;
        const rev = "main";
        expect(UrlParts(repo, path, line, rev)).toEqual(
            expect.objectContaining({
                hostname: "//bitbucket.internal.com",
                project: "YourOrganization",
                repo: "RepoOne",
                path: path,
                rev: rev,
                anchor: "#" + line,
            })
        );
    });
});

describe("UrlToRepo", () => {
    const sshRepo = {
        url: "git@github.com:org/repo.git",
        "url-pattern": {
            "base-url": "{url}/blob/{rev}/{path}{anchor}",
            anchor: "#L{line}",
        },
    };

    test.each([undefined, null, ""])(
        "omits links requiring a missing revision (%s)",
        (rev) => {
            expect(UrlToRepo(sshRepo, "path/file", null, rev)).toBeUndefined();
        }
    );

    test("links excluded files without a revision when the template allows it", () => {
        const repo = {
            ...sshRepo,
            "url-pattern": { "base-url": "{url}/files/{path}{anchor}" },
        };
        expect(UrlToRepo(repo, "path/file")).toBe(
            "//github.com/org/repo/files/path/file"
        );
    });

    test("links files and search result lines at the indexed revision", () => {
        expect(UrlToRepo(sshRepo, "path/file", null, "abc123")).toBe(
            "//github.com/org/repo/blob/abc123/path/file"
        );
        expect(UrlToRepo(sshRepo, "path/file", 12, "abc123")).toBe(
            "//github.com/org/repo/blob/abc123/path/file#L12"
        );
    });

    test("Generate url from repo with default values", () => {
        const repo = {
            url: "https://www.github.com/YourOrganization/RepoOne.git",
            "url-pattern": {
                "base-url": "{url}/blob/{rev}/{path}{anchor}",
                anchor: "#L{line}",
            },
        };
        const path = "test.txt";
        const line = null;
        const rev = "main";
        expect(UrlToRepo(repo, path, line, rev)).toBe(
            "https://www.github.com/YourOrganization/RepoOne/blob/main/test.txt"
        );
    });
});
