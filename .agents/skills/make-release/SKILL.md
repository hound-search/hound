---
name: make-release
description: Drafts Hound release notes, then tags and publishes the GitHub release only after the user says "ship it". Use when asked to prepare an explicit Hound version or a major, minor, or patch release, draft release notes, publish an approved release, or resume an interrupted release.
---

# Make a Hound release

Work from the repository root with Node.js, Git, and an authenticated `gh` for `hound-search/hound`. Drafting and shipping are separate steps; a request for a version or a bump never authorizes publishing.

## 1. Resolve the version

Require exactly one release intent: an explicit stable `X.Y.Z` (optionally prefixed with `v`), or `major`, `minor`, or `patch`. If it is missing, incomplete, or ambiguous, stop and ask. Verify that `origin` points to `hound-search/hound`, then fetch `origin/main` and tags with `git fetch --tags origin main` without forcing tag updates. Run the read-only preflight script to resolve the version, check release ordering and ancestry, and detect existing tags and GitHub releases:

```sh
node .agents/skills/make-release/scripts/preflight.mjs draft <version-or-bump>
```

Use the values in the JSON output; don't calculate the version or select the commit yourself. If preflight fails, report its error and stop. Ask the user to correct invalid or conflicting release input; do not silently choose another version.

## 2. Draft and request review

1. Record the returned `version`, `baseline`, and `commit`. Review the commits and net changes from the baseline to that SHA, not changes in the working tree.
2. Create the returned `file` (`RELEASE-X.Y.Z.md`) at the repository root. Do not overwrite an existing draft without asking. Use the format of `release-notes-0.8.0.md` if present, or this example:

   ```markdown
   ## What's Changed

   - **Feature name.** Explain what changed for the user in one or two short sentences. — @contributor ([#123](https://github.com/hound-search/hound/pull/123))
   ```

   List only user-visible changes. Group related work and call out upgrade or compatibility changes that affect users. Credit contributors by verified GitHub `@handles`, never display names. End each bullet with links to the associated PRs; use GitHub commit and PR metadata to verify attribution and associations. If a change has no associated PR, link the commit instead. Do not invent handles or PR numbers; ask if attribution is unclear.
3. Tell the user which file and commit the draft covers. Ask them to review and edit the file as needed, and to say **"ship it"** when they approve it. Stop here. Do not create or push a tag or create even a draft GitHub release at this stage.

## 3. Ship after approval

Proceed only after the user says **"ship it"** for this specific draft. If the draft or its recorded version, baseline, or commit is unclear, stop and ask. Use the current, user-edited contents of `RELEASE-X.Y.Z.md` as-is. Fetch `origin/main` and tags again and run preflight using the values recorded during drafting:

```sh
node .agents/skills/make-release/scripts/preflight.mjs ship "$version" "$baseline" "$approved_sha"
```

`ship` is for a new attempt. If the reviewed baseline or `origin/main` changed, stop and ask for a fresh review and approval. For an interrupted attempt, use `resume` in place of `ship` only when the user asks to retry the same approved release. Do not infer the approved commit from an existing tag. If the notes changed after approval, ask the user to review them and say **"ship it"** again before resuming.

If preflight returns `complete`, share the existing release URL and stop. Otherwise verify the approved commit with `make` and `make validate` in a checkout of that commit without unrelated tracked changes. Stop on failure. Run preflight again after validation and before changing any refs or creating a release. Follow only the returned `next` action:

| `next` | Action |
| --- | --- |
| `tag` | `git tag -a "v${version}" "$approved_sha" -m "${version}"` |
| `push` | `git push --no-follow-tags origin "refs/tags/v${version}"` |
| `publish` | `gh release create "v${version}" --repo hound-search/hound --verify-tag --title "$version" --notes-file "RELEASE-${version}.md"` |
| `complete` | Share the release URL. Do not write anything. |

After a successful tag or push, run preflight in `resume` mode before the next action; this is still the same approved attempt. Stop if preflight fails or does not advance to the expected next action. Never force-push, replace or delete a tag, or regenerate the approved notes. If a command fails, report what succeeded and ask whether to resume. After publishing, use preflight in `resume` mode to verify the release and share its URL.
