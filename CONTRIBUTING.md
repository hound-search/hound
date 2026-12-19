# Contributing to Hound

We welcome (and appreciate) contributions from the community! Give this guide a quick read to ensure your contribution
goes as smoothly as possible.

## Submitting contributions

If you're just getting started, this guide will help get you started
[hacking on hound](https://github.com/hound-search/hound#hacking-on-hound).

Once you're ready, open a [pull request](https://github.com/hound-search/hound/compare) with a clear description of
your changes (you can read more about pull requests on GitHub [here](http://help.github.com/pull-requests/)).

When you send a pull request, please be sure to include:

-   unit tests that validate that your changes work as expected (both for Go and for JavaScript changes)
-   keep code comments to a minimal. only include comments when there is a subtle detail that humans are likely to miss. otherwise, aim for code that is easily understood without comments.
-   one or more examples, if necessary.

### Formatting code

Run `make fmt` from the repository root to format Go and frontend code. For Go only, run `make fmt-go`.
It uses the module's `goimports` tool and groups local imports separately.

Frontend formatting uses the root package's lockfile-pinned Prettier and `.prettierrc`. If your editor formats on
save, use that same local Prettier installation and config to avoid unrelated formatting changes.

### Opting in to a Docker build

Pull requests do not build Docker images by default. To build one before merging, open **Actions → Go → Run workflow**
and select your PR branch, or run `gh workflow run go.yaml --ref <branch>`. You need write access, and the branch must
be in this repository. Manual runs build both AMD64 and ARM64 images without publishing them.

## More

Hound is a volunteer effort. We do our best to try and review contributions in a timely manner. Any code or feedback
you share with us is hugely appreciated.

## AI Tool

If you’re using AI tools, stick to these guidelines:

-   Keep PRs as small and focussed as possible
-   Avoid any unnecessary changes, such as moving or refactoring code (unless that is the explicit intention of the PR)
-   Review all generated code yourself before opening a PR, and ensure that you understand it. The inability to answer questions about the code you have submitted may result in your PR being rejected or delayed.
-   Engage with the community review process and expect to make revisions
-   Do not flood repositories with many PRs or Issues
