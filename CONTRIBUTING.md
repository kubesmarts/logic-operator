# Contributing

## Build and test

From the repository root, run `make sync-configs`, `make manifests generate`, `make lint`, `make build` and `make test`. Check the generated diff. For gateway or cluster behavior, run `make test-gateway-integration` or `make setup-test-e2e` followed by `make test-e2e` as appropriate.

## Pull requests

Start from an issue and use a Conventional Commit PR title. Answer the three template questions: why is the change needed, what changed, and how did you verify it? Link the issue with `Fix:` when the PR completes it, or `Refs:` for partial umbrella work. Add user-facing changes to [CHANGELOG.md](CHANGELOG.md). See the [shared contribution guide](https://github.com/kubesmarts/logic-agents/blob/main/CONTRIBUTING.md) and the [repository instructions](AGENTS.md).
