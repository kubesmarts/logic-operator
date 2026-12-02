# Changelog

## [Unreleased]

### Added

### Changed

- Workflow Gateway uses the Quarkus Flow 1.4.0 `/sync` endpoint for synchronous execution and no longer sends the deprecated `wait` parameter. Sync responses now contain the workflow output directly.
- Workflow Gateway locates instances missing from its cache through the runner `discovery` endpoint before routing suspend, resume, and cancel.

### Deprecated

### Removed

### Fixed

- Workflow Gateway instance operations failed with `instance not found` because the lease holder was dialed by bare pod name, which cluster DNS cannot resolve. The gateway now resolves the holder Pod and routes operations to its IP, and logs the destination when a request to a runner pod fails (#39).
- Workflow Gateway instance operations return 405 (with fault detail) for terminated instances, 503 for active instances the runner cannot reach or no longer knows, and 404 for unknown instances, using Data Index state (#40).

### Security
