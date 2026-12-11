# Release versions used by builds and runtime defaults.
# Override individual values on the make command line or in the environment.
GIT_COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)

# VERSION remains a compatibility alias for existing release commands.
ifneq ($(origin VERSION), undefined)
OPERATOR_VERSION ?= $(VERSION)
endif
OPERATOR_VERSION ?= 2.0.0-Alpha4
VERSION ?= $(OPERATOR_VERSION)

# Keep these streams independently configurable even while their defaults align.
GATEWAY_VERSION ?= 2.0.0-Alpha4
DATA_INDEX_VERSION ?= 2.0.0-Alpha4
QUARKUS_FLOW_RUNNER_VERSION ?= 1.4.0
DB_MIGRATOR_VERSION ?= 2.0.0-Alpha4
VECTOR_VERSION ?= 0.54.0

# Packaging flavor of the published Data Index image tag (not part of the version).
# Keep in sync with DataIndexImageFlavor in api/version/version.go.
DATA_INDEX_IMAGE_FLAVOR ?= postgresql

# Vector is an upstream image, so its default image is an explicit value that
# can be overridden on its own (e.g. for a mirror).
VECTOR_IMAGE ?= timberio/vector:$(VECTOR_VERSION)-distroless-libc

# logic-apps tag that provides the Vector config embedded in the operator
# (synced by `make sync-configs`). Bump it together with the versions above on
# each release. Use `main` only to test unreleased logic-apps changes.
LOGIC_APPS_REPO ?= https://github.com/kubesmarts/logic-apps
LOGIC_APPS_REF ?= 8a308f1ee2848489961754ced2afae55d8b99b27
