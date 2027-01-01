import assert from "node:assert/strict";
import { test } from "node:test";
import { parseArgs, planRelease } from "./preflight.mjs";

const base = "a".repeat(40);
const main = "b".repeat(40);
const newer = "c".repeat(40);
const candidate = "refs/tags/v0.11.0";
const draft = (...args) => parseArgs(["draft", ...args]);
const approved = (mode) => parseArgs([mode, "0.11.0", "v0.10.0", main]);

function state(remoteRefs = {}, { local, releases = [] } = {}) {
    return {
        refs: new Map(
            Object.entries({
                "refs/heads/main": main,
                "refs/tags/v0.9.9": base,
                "refs/tags/v0.10.0": base,
                ...remoteRefs,
            })
        ),
        localTag: (ref) => (ref === candidate ? local : undefined),
        releases,
        isAncestor: (from, to) =>
            [base, main, newer].indexOf(from) <=
            [base, main, newer].indexOf(to),
    };
}

test("rejects missing, ambiguous, or malformed versions", () => {
    for (const args of [
        [],
        ["minor", "patch"],
        ["0.8"],
        ["0.08.0"],
        ["0.8.0-rc.1"],
        ["0.8.0+1"],
        ["0.8.0\n"],
    ]) {
        assert.throws(() => draft(...args), /Specify one|Use a stable/);
    }
});

test("compares numeric versions and resolves all three bumps", () => {
    assert.deepEqual(planRelease(draft("minor"), state()), {
        version: "0.11.0",
        tag: "v0.11.0",
        baseline: "v0.10.0",
        commit: main,
        file: "RELEASE-0.11.0.md",
        next: "draft",
    });
    assert.equal(planRelease(draft("major"), state()).version, "1.0.0");
    assert.equal(planRelease(draft("patch"), state()).version, "0.10.1");
    assert.equal(planRelease(draft("v0.11.0"), state()).version, "0.11.0");
    assert.throws(() => planRelease(draft("0.9.10"), state()), /must be newer/);
});

test("blocks duplicate local tags, remote tags, and GitHub draft releases", () => {
    for (const conflicting of [
        state({}, { local: main }),
        state({ [candidate]: main }),
        state({}, { releases: [{ tag_name: "v0.11.0", draft: true }] }),
    ]) {
        assert.throws(
            () => planRelease(approved("ship"), conflicting),
            /already exists/
        );
    }
});

test("requires the approved main tip on first ship and valid ancestry on resume", () => {
    assert.equal(planRelease(approved("ship"), state()).next, "tag");
    assert.throws(
        () =>
            planRelease(approved("ship"), state({ "refs/heads/main": newer })),
        /main changed/
    );
    assert.throws(
        () =>
            planRelease(approved("resume"), state({ "refs/heads/main": base })),
        /release order/
    );
    assert.throws(
        () =>
            planRelease(
                approved("resume"),
                state({ "refs/tags/v0.12.0": newer })
            ),
        /must be newer/
    );
});

test("resumes only the unfinished step and verifies peeled tag targets", () => {
    assert.equal(planRelease(approved("resume"), state()).next, "tag");
    assert.equal(
        planRelease(approved("resume"), state({}, { local: main })).next,
        "push"
    );
    assert.equal(
        planRelease(
            approved("resume"),
            state({
                [candidate]: "d".repeat(40),
                [`${candidate}^{}`]: main,
                "refs/heads/main": newer,
            })
        ).next,
        "publish"
    );
    assert.throws(
        () =>
            planRelease(
                approved("resume"),
                state({
                    [candidate]: main,
                    [`${candidate}^{}`]: newer,
                })
            ),
        /already points/
    );
    assert.throws(
        () => planRelease(approved("resume"), state({}, { local: newer })),
        /already points/
    );
});

test("recognizes a completed release but refuses a conflicting record", () => {
    const url = "https://github.com/hound-search/hound/releases/tag/v0.11.0";
    const release = {
        tag_name: "v0.11.0",
        name: "0.11.0",
        html_url: url,
        draft: false,
        prerelease: false,
    };
    assert.equal(
        planRelease(
            approved("resume"),
            state({ [candidate]: main }, { releases: [release] })
        ).url,
        url
    );
    assert.throws(
        () =>
            planRelease(approved("resume"), state({}, { releases: [release] })),
        /conflicting/
    );
    assert.throws(
        () =>
            planRelease(
                approved("resume"),
                state(
                    { [candidate]: main },
                    {
                        releases: [{ ...release, draft: true }],
                    }
                )
            ),
        /conflicting/
    );
});
