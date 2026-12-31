---
name: make-release
description: Draft Hound release notes for a version or a major, minor, or patch bump, then tag and publish the GitHub release only after the user says "ship it".
---

# Make a Hound release

Work from the repository root. Use Git and an authenticated `gh` for `hound-search/hound`. Drafting and shipping are separate steps; a request for a version or a bump never authorizes publishing.

## 1. Resolve the version

- Require exactly one release intent: an explicit `X.Y.Z` (optionally prefixed with `v`), or `major`, `minor`, or `patch`. If it is missing, incomplete, or ambiguous, stop and ask which version or bump the user wants.
- Verify `origin` points to `hound-search/hound`. Fetch `origin/main` and tags without forcing tag updates. Check the live remote tags with `git ls-remote --tags --refs origin` and check GitHub release records, including drafts, using `gh api --paginate repos/hound-search/hound/releases`. Do not guess from stale local tags or GitHub's `latest` marker if these checks fail.
- Hound publishes stable versions. After removing an optional `v`, require `^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`; do not accept leading zeros, prereleases, or build metadata. Use `X.Y.Z` for the version and `vX.Y.Z` for its Git tag.
- Find the highest existing stable version from the remote `vX.Y.Z` tags by comparing the three components numerically, not lexicographically. Ignore historical tags that don't match this format. For a bump, increment the specified component and reset components to its right to zero. For an explicit version, require it to be strictly greater than the highest stable version.
- Stop if there is no baseline, the proposed tag already exists locally or remotely, a GitHub release already uses the proposed tag, or GitHub advertises a stable release at or above the proposed version. Also stop if the baseline does not resolve to an ancestor of the fetched `origin/main`. Explain the conflict and ask for a correction; never move a tag, silently choose another version, or publish from an unrelated branch.

## 2. Draft and request review

1. Record the normalized version, baseline tag, and exact `origin/main` commit SHA. Review the commits and net changes from the baseline to that SHA, not changes in the working tree.
2. Create `RELEASE-X.Y.Z.md` at the repository root. Do not overwrite an existing draft without asking. Use the format of `release-notes-0.8.0.md` if present, or this example:

   ```markdown
   ## What's Changed

   - **Feature name.** Explain what changed for the user in one or two short sentences. — @contributor ([#123](https://github.com/hound-search/hound/pull/123))
   ```

   List only user-visible changes. Group related work and call out upgrade or compatibility changes that affect users. Credit contributors by verified GitHub `@handles`, never display names. End each bullet with links to the associated PRs; use GitHub commit and PR metadata to verify attribution and associations. If a change has no associated PR, link the commit instead. Do not invent handles or PR numbers; ask if attribution is unclear.
3. Tell the user which file and commit the draft covers. Ask them to review and edit the file as needed, and to say **"ship it"** when they approve it. Stop here. Do not create or push a tag or create even a draft GitHub release at this stage.

## 3. Ship after approval

- Proceed only after the user says **"ship it"** for this specific draft. If the draft or its recorded version, baseline, or commit is unclear, stop and ask. Use the current, user-edited contents of `RELEASE-X.Y.Z.md` as-is.
- Repeat the remote version, duplicate, and ancestry checks. Require the baseline and `origin/main` SHA to match what the user reviewed. If anything changed, stop, explain what changed, and ask for a fresh review and approval before shipping.
- Verify the approved commit with `make` and `make validate` in a checkout of that commit without unrelated tracked changes. Stop on failure. Then recheck the remote target and version before tagging.
- Create an annotated tag at the approved SHA and push only that tag. After the push succeeds, publish the GitHub release with the bare version as its entire title:

  ```sh
  git tag -a "v${version}" "$approved_sha" -m "${version}"
  git push origin "refs/tags/v${version}"
  gh release create "v${version}" --repo hound-search/hound --verify-tag \
    --title "$version" --notes-file "RELEASE-${version}.md"
  ```

  Run each command only if the previous one succeeded. Never force-push, replace an existing tag, or regenerate the approved notes. If a step fails after the tag is created or pushed, report exactly what succeeded and stop; do not delete or move the tag. On success, share the GitHub release URL.
