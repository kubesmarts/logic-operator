# Changelog

## [Unreleased]

## [2.0.0-Beta1]

### Added

- Component images resolve from `RELATED_IMAGE_*` environment variables on the manager Deployment (OLM `spec.relatedImages`), falling back to the images built into the operator (#129).
- Operator-managed objects carry `app.kubernetes.io/component`, `part-of` and `version` labels (`version` is `custom` for user-provided images), and `logic.kubesmarts.org/operator-version` on object metadata and custom resources (#114).
- `ClusterLogicPlatform` component statuses and `LogicFlowRuntime` status report the observed `image` and `imageDigest` (#114).
- Vector has its own `VECTOR_VERSION` and `VECTOR_IMAGE` build settings.

### Changed

- The operator, Workflow Gateway, Data Index and DB Migrator default to `2.0.0-Beta1`. Both Quarkus Flow Runner variants use `1.5.1`.
- Vector now collects logs only from pods labeled `app.kubernetes.io/managed-by=logic-operator` in the configured workflow namespaces.
- `DATA_INDEX_VERSION` holds only the semantic version; the `-postgresql` flavor is applied when building the image tag. Published image tags are unchanged.
- Workflow Gateway uses the Quarkus Flow `/sync` endpoint for synchronous execution and no longer sends the deprecated `wait` parameter. Sync responses now contain the workflow output directly.
- Workflow Gateway locates instances missing from its cache through the runner `discovery` endpoint before routing suspend, resume, and cancel.

### Deprecated

### Removed

### Fixed

- Workflow Gateway instance operations failed with `instance not found` because the lease holder was dialed by bare pod name, which cluster DNS cannot resolve. The gateway now resolves the holder Pod and routes operations to its IP, and logs the destination when a request to a runner pod fails (#39).
- Workflow Gateway instance operations return 405 (with fault detail) for terminated instances, 503 for active instances the runner cannot reach or no longer knows, and 404 for unknown instances, using Data Index state (#40).

### Security
