---
name: prepare-release
description: Prepare a local logic-operator release branch, upgrade component versions, regenerate deployment and documentation files, and verify the release artifacts.
---

# Prepare a logic-operator release

## Start from upstream main

Follow the repository's `logic-start-work` instructions. Inspect `git status --short --branch`, `git worktree list`, and `git remote -v`. Identify the remote for `kubesmarts/logic-operator` (often `upstream` when `origin` is a fork). Reuse the intended branch when resuming a release and preserve any work in progress.

For a new release, use the issue branch selected by `logic-start-work` or the release branch agreed with the user, for example `codex/release-<version>`. In a clean checkout, set `remote` and `branch` to those names and run:

```sh
git switch main
git pull --ff-only "$remote" main
git rev-parse HEAD "$remote/main"
```

Confirm the two revisions match before running `git switch -c "$branch"`. If local main has additional commits, preserve them and branch directly from the verified upstream revision.

## Update release inputs

1. Read the old defaults in `versions.mk` and apply the requested operator, gateway, Data Index, DB Migrator, and Quarkus Flow Runner versions. Keep each variable independently configurable. Use bare versions here. Image assembly supplies the Data Index packaging suffix and both runner variant suffixes. Vector has its own upstream version.
2. Verify the intended logic-apps tag exists in the repository identified by `LOGIC_APPS_REPO`, then set `LOGIC_APPS_REF` to that tag. Report a missing release dependency before substituting another revision.
3. Update the operator image's `newTag` in `config/manager/kustomization.yaml`. Search tracked files for the previous versions with `git grep -nF`. Update current README links, chart examples, release workflow examples and the changelog. Preserve historical versions in decision records and version-independent test fixtures.
4. From the repository root, run the generators:

   ```sh
   make sync-configs
   make docs-versions related-images
   make print-versions
   ```

   Verify that the embedded PostgreSQL config matches the release tag byte for byte. Set `tag` to the value of `LOGIC_APPS_REF` and compare the two Git blob IDs:

   ```sh
   git hash-object internal/controller/configs/vector/mode1-postgresql/vector.yaml
   gh api "repos/kubesmarts/logic-apps/contents/data-index/collectors/vector/mode1-postgresql/vector.yaml?ref=$tag" --jq .sha
   ```

   Resolve any mismatch before preparing the PR. Review the synced Vector configuration, Antora descriptor and version attributes, and the manager Deployment's related images. Compare the printed versions with the requested values.

## Verify the local release

- Run `make build test` and build the site with `npm run build` in `docs/antora`. Check versioned README links against the generated site.
- Run `make helm-package`. Render each resulting chart in `dist/helm` with `helm template` and check the operator, related component images and both runner tags.
- Review `git status --short`, the generated diff, and `git diff --check`. Report which checks passed and identify any pending gateway integration or Kubernetes E2E checks. The release validation jobs are defined in `.github/workflows/release.yaml`.
- For a local preparation request, hand back the branch and working-tree changes. Follow the repository's authorization rules for commits, pushes, PRs, tagging and publishing.
