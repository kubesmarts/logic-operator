include versions.mk

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

VERSION_PACKAGE = github.com/kubesmarts/logic-operator/api/version
DOCS_VERSION_ATTRIBUTES = docs/antora/modules/ROOT/partials/versions.adoc
VERSION_LDFLAGS = -X $(VERSION_PACKAGE).gitCommit=$(GIT_COMMIT) \
	-X $(VERSION_PACKAGE).operatorVersion=$(OPERATOR_VERSION) \
	-X $(VERSION_PACKAGE).workflowGatewayVersion=$(GATEWAY_VERSION) \
	-X $(VERSION_PACKAGE).dataIndexVersion=$(DATA_INDEX_VERSION) \
	-X $(VERSION_PACKAGE).quarkusFlowRunnerVersion=$(QUARKUS_FLOW_RUNNER_VERSION) \
	-X $(VERSION_PACKAGE).dbMigratorVersion=$(DB_MIGRATOR_VERSION) \
	-X $(VERSION_PACKAGE).vectorVersion=$(VECTOR_VERSION) \
	-X $(VERSION_PACKAGE).vectorImage=$(VECTOR_IMAGE)
VERSION_BUILD_ARGS = --build-arg GIT_COMMIT=$(GIT_COMMIT) \
	--build-arg OPERATOR_VERSION=$(OPERATOR_VERSION) \
	--build-arg GATEWAY_VERSION=$(GATEWAY_VERSION) \
	--build-arg DATA_INDEX_VERSION=$(DATA_INDEX_VERSION) \
	--build-arg QUARKUS_FLOW_RUNNER_VERSION=$(QUARKUS_FLOW_RUNNER_VERSION) \
	--build-arg DB_MIGRATOR_VERSION=$(DB_MIGRATOR_VERSION) \
	--build-arg VECTOR_VERSION=$(VECTOR_VERSION) \
	--build-arg VECTOR_IMAGE=$(VECTOR_IMAGE)

# CHANNELS define the bundle channels used in the bundle.
# Add a new line here if you would like to change its default config. (E.g CHANNELS = "candidate,fast,stable")
# To re-generate a bundle for other specific channels without changing the standard setup, you can:
# - use the CHANNELS as arg of the bundle target (e.g make bundle CHANNELS=candidate,fast,stable)
# - use environment variables to overwrite this value (e.g export CHANNELS="candidate,fast,stable")
ifneq ($(origin CHANNELS), undefined)
BUNDLE_CHANNELS := --channels=$(CHANNELS)
endif

# DEFAULT_CHANNEL defines the default channel used in the bundle.
# Add a new line here if you would like to change its default config. (E.g DEFAULT_CHANNEL = "stable")
# To re-generate a bundle for any other default channel without changing the default setup, you can:
# - use the DEFAULT_CHANNEL as arg of the bundle target (e.g make bundle DEFAULT_CHANNEL=stable)
# - use environment variables to overwrite this value (e.g export DEFAULT_CHANNEL="stable")
ifneq ($(origin DEFAULT_CHANNEL), undefined)
BUNDLE_DEFAULT_CHANNEL := --default-channel=$(DEFAULT_CHANNEL)
endif
BUNDLE_METADATA_OPTS ?= $(BUNDLE_CHANNELS) $(BUNDLE_DEFAULT_CHANNEL)

# IMAGE_TAG_BASE defines the docker.io namespace and part of the image name for remote images.
# This variable is used to construct full image tags for bundle and catalog images.
#
# For example, running 'make bundle-build bundle-push catalog-build catalog-push' will build and push both
# kubesmarts.org/logic-operator-bundle:$OPERATOR_VERSION and kubesmarts.org/logic-operator-catalog:$OPERATOR_VERSION.
IMAGE_TAG_BASE ?= kubesmarts.org/logic-operator

# BUNDLE_IMG defines the image:tag used for the bundle.
# You can use it as an arg. (E.g make bundle-build BUNDLE_IMG=<some-registry>/<project-name-bundle>:<tag>)
BUNDLE_IMG ?= $(IMAGE_TAG_BASE)-bundle:v$(OPERATOR_VERSION)

# Workflow Gateway image configuration
GATEWAY_IMAGE_TAG_BASE ?= quay.io/kubesmarts/workflow-gateway
GATEWAY_IMG ?= $(GATEWAY_IMAGE_TAG_BASE):$(GATEWAY_VERSION)

# BUNDLE_GEN_FLAGS are the flags passed to the operator-sdk generate bundle command
BUNDLE_GEN_FLAGS ?= -q --overwrite --version $(OPERATOR_VERSION) $(BUNDLE_METADATA_OPTS)

# USE_IMAGE_DIGESTS defines if images are resolved via tags or digests
# You can enable this value if you would like to use SHA Based Digests
# To enable set flag to true
USE_IMAGE_DIGESTS ?= false
ifeq ($(USE_IMAGE_DIGESTS), true)
	BUNDLE_GEN_FLAGS += --use-image-digests
endif

# Set the Operator SDK version to use. By default, what is installed on the system is used.
# This is useful for CI or a project to utilize a specific version of the operator-sdk toolkit.
OPERATOR_SDK_VERSION ?= v1.42.2
# Image URL to use all building/pushing image targets
IMG ?= controller:latest

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# CONTAINER_TOOL defines the container tool to be used for building images.
# Be aware that the target commands are only tested with Docker which is
# scaffolded by default. However, you might want to replace it to use other
# tools. (i.e. podman)
CONTAINER_TOOL ?= docker

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

.PHONY: print-versions
print-versions: ## Print resolved release versions and source commit as key=value lines.
	@printf 'operator_version=%s\ngateway_version=%s\ndata_index_version=%s\nquarkus_flow_runner_version=%s\ndb_migrator_version=%s\nvector_version=%s\nvector_image=%s\ngit_commit=%s\n' \
		'$(OPERATOR_VERSION)' '$(GATEWAY_VERSION)' '$(DATA_INDEX_VERSION)' \
		'$(QUARKUS_FLOW_RUNNER_VERSION)' '$(DB_MIGRATOR_VERSION)' '$(VECTOR_VERSION)' '$(VECTOR_IMAGE)' '$(GIT_COMMIT)'

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk command is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

##@ Documentation

.PHONY: docs-versions
docs-versions: ## Generate Antora version attributes from versions.mk.
	@mkdir -p $(dir $(DOCS_VERSION_ATTRIBUTES))
	@printf '%s\n' \
		'// Generated by make docs-versions from versions.mk; do not edit by hand.' \
		':operator-version: $(OPERATOR_VERSION)' \
		':workflow-gateway-version: $(GATEWAY_VERSION)' \
		':data-index-version: $(DATA_INDEX_VERSION)' \
		':quarkus-flow-runner-version: $(QUARKUS_FLOW_RUNNER_VERSION)' \
		':db-migrator-version: $(DB_MIGRATOR_VERSION)' \
		':vector-version: $(VECTOR_VERSION)' \
		> $(DOCS_VERSION_ATTRIBUTES)
	@awk -v v='$(OPERATOR_VERSION)' ' \
		/^version:/ { print "version: " v; next } \
		/^display_version:/ { print "display_version: " v; next } \
		{ print } \
	' docs/antora/antora.yml > docs/antora/antora.yml.tmp
	@mv docs/antora/antora.yml.tmp docs/antora/antora.yml

##@ Helm charts

.PHONY: helm-package
helm-package: kustomize ## Generate and package both Helm charts and CRDs for a release (requires Helm).
	python3 tools/package-helm-charts.py $(OPERATOR_VERSION)

##@ Development

# CRD generator options; field descriptions are dropped to keep CRDs under etcd's request size limit.
CRD_OPTIONS ?= crd:maxDescLen=0

.PHONY: manifests
manifests: controller-gen ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	$(CONTROLLER_GEN) rbac:roleName=manager-role $(CRD_OPTIONS) webhook paths="./api/..." paths="./cmd/..." paths="./internal/..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate: controller-gen ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./api/..." paths="./cmd/..." paths="./internal/..."

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...
	cd workflow-gateway && go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...
	cd workflow-gateway && go vet ./...

.PHONY: test
test: manifests generate fmt vet setup-envtest ## Run tests.
	KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" go test -ldflags "$(VERSION_LDFLAGS)" $$(go list ./... | grep -v /e2e) -coverprofile cover.out
	cd workflow-gateway && KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" go test -ldflags "$(VERSION_LDFLAGS)" -v ./... -coverprofile ../cover-gateway.out

.PHONY: test-gateway-integration
test-gateway-integration: ## Run workflow gateway integration tests (mounts local testdata/workflows into runner container)
	cd workflow-gateway && go test -ldflags "$(VERSION_LDFLAGS)" -tags=integration ./test/integration/... -v

##@ E2E Tests
#
# E2E test workflow:
#   1. make setup-test-e2e   # One-time: creates cluster, installs cert-manager, deploys operator
#   2. make test-e2e         # Run tests (can repeat without rebuilding)
#   3. make cleanup-test-e2e # Clean up when done
#
# The setup-test-e2e target creates a Kind cluster and installs all required infrastructure:
# - Kind cluster (KIND_CLUSTER name) with ingress-ready node labels and port mappings
# - ingress-nginx (for routing and sticky session tests)
# - cert-manager
# - Operator image (builds and loads E2E_IMG)
# - Required test images (postgres, quarkus-flow-runner, data-index)
# - CRDs and operator deployment
#
KIND_CLUSTER ?= logic-operator-test-e2e
KIND_OPERATOR_IMG ?= quay.io/kubesmarts/logic-operator:$(OPERATOR_VERSION)
E2E_IMG ?= $(KIND_OPERATOR_IMG)

.PHONY: setup-test-e2e
setup-test-e2e: manifests generate fmt vet ## Set up complete E2E test infrastructure (cluster, cert-manager, operator)
	@command -v $(KIND) >/dev/null 2>&1 || { \
		echo "Kind is not installed. Please install Kind manually."; \
		exit 1; \
	}
	@echo "Setting up E2E test infrastructure..."
	@case "$$($(KIND) get clusters)" in \
		*"$(KIND_CLUSTER)"*) \
			echo "Kind cluster '$(KIND_CLUSTER)' already exists." ;; \
		*) \
			echo "Creating Kind cluster '$(KIND_CLUSTER)'..."; \
			$(KIND) create cluster --name $(KIND_CLUSTER) --config hack/kind-config.yaml; \
			echo "Waiting for node to be Ready..."; \
			$(KUBECTL) wait --for=condition=Ready node --all --timeout=90s; \
			echo "Installing ingress-nginx..."; \
			$(KUBECTL) apply -f $(INGRESS_NGINX_URL); \
			echo "Waiting for ingress-nginx deployment to exist..."; \
			for i in $$(seq 1 30); do $(KUBECTL) get deployment -n ingress-nginx ingress-nginx-controller >/dev/null 2>&1 && break || sleep 2; done; \
			echo "Waiting for ingress-nginx to be ready..."; \
			$(KUBECTL) wait --namespace ingress-nginx --for=condition=ready pod --selector=app.kubernetes.io/component=controller --timeout=120s ;; \
	esac
	@echo "Checking if cert-manager is installed..."
	@if ! $(KUBECTL) get namespace cert-manager >/dev/null 2>&1; then \
		echo "Installing cert-manager $(CERT_MANAGER_VERSION)..."; \
		$(KUBECTL) apply -f $(CERT_MANAGER_URL); \
		echo "Waiting for cert-manager deployments to be ready..."; \
		$(KUBECTL) wait --namespace cert-manager --for=condition=available deployment --all --timeout=120s; \
	else \
		echo "cert-manager is already installed."; \
	fi
	@echo "Waiting for cert-manager CRDs to be established..."
	@$(KUBECTL) wait --for condition=established --timeout=60s crd/certificates.cert-manager.io crd/issuers.cert-manager.io
	@echo "Verifying cert-manager API is responsive..."
	@for i in 1 2 3 4 5; do \
		if $(KUBECTL) get certificates --all-namespaces >/dev/null 2>&1; then \
			echo "cert-manager API is ready"; \
			break; \
		else \
			echo "Waiting for cert-manager API to be responsive (attempt $$i/5)..."; \
			sleep 3; \
		fi; \
	done
	@echo "Building operator image $(E2E_IMG)..."
	$(CONTAINER_TOOL) build $(VERSION_BUILD_ARGS) -t $(E2E_IMG) .
	@echo "Loading operator image into Kind cluster..."
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(E2E_IMG)" "$(KIND)"
	@echo "Loading postgres image for E2E tests..."
	@docker image inspect $(POSTGRES_IMG) >/dev/null 2>&1 || docker pull $(POSTGRES_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(POSTGRES_IMG)" "$(KIND)"
	@echo "Loading quarkus-flow-runner (minimal) image for E2E tests..."
	@docker image inspect $(QUARKUS_FLOW_RUNNER_MINIMAL_IMG) >/dev/null 2>&1 || docker pull $(QUARKUS_FLOW_RUNNER_MINIMAL_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(QUARKUS_FLOW_RUNNER_MINIMAL_IMG)" "$(KIND)"
	@echo "Loading quarkus-flow-runner (standard) image for E2E tests..."
	@docker image inspect $(QUARKUS_FLOW_RUNNER_STANDARD_IMG) >/dev/null 2>&1 || docker pull $(QUARKUS_FLOW_RUNNER_STANDARD_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(QUARKUS_FLOW_RUNNER_STANDARD_IMG)" "$(KIND)"
	@echo "Loading logic-data-index image for E2E tests..."
	@docker image inspect $(DATA_INDEX_IMG) >/dev/null 2>&1 || docker pull $(DATA_INDEX_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(DATA_INDEX_IMG)" "$(KIND)"
	@echo "Loading logic-db-migrator image for E2E tests..."
	@docker image inspect $(DB_MIGRATOR_IMG) >/dev/null 2>&1 || docker pull $(DB_MIGRATOR_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(DB_MIGRATOR_IMG)" "$(KIND)"
	@echo "Loading Vector image for E2E tests..."
	@docker image inspect $(VECTOR_IMG) >/dev/null 2>&1 || docker pull $(VECTOR_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(VECTOR_IMG)" "$(KIND)"
	@echo "Loading curl image for E2E tests..."
	@docker image inspect $(CURL_IMG) >/dev/null 2>&1 || docker pull $(CURL_IMG)
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(CURL_IMG)" "$(KIND)"
	@echo "Building workflow-gateway image for E2E tests..."
	$(CONTAINER_TOOL) build -t $(GATEWAY_IMG) -f workflow-gateway/Dockerfile .
	@echo "Loading workflow-gateway image into Kind cluster..."
	tools/load-kind-image.sh "$(KIND_CLUSTER)" "$(GATEWAY_IMG)" "$(KIND)"
	@echo "Installing CRDs..."
	$(MAKE) install
	@echo "Deploying operator..."
	$(MAKE) deploy IMG=$(E2E_IMG)
	@echo "Waiting for operator to be ready..."
	@kubectl wait --namespace logic-operator-system \
		--for=condition=ready pod \
		--selector=control-plane=controller-manager \
		--timeout=120s
	@echo "Waiting for webhook CA bundles to be injected..."
	@bash -c 'while [ -z "$$(kubectl get validatingwebhookconfiguration logic-operator-validating-webhook-configuration -o jsonpath="{.webhooks[0].clientConfig.caBundle}" 2>/dev/null)" ]; do echo "Waiting for validating webhook CA bundle..."; sleep 5; done'
	@bash -c 'while [ -z "$$(kubectl get mutatingwebhookconfiguration logic-operator-mutating-webhook-configuration -o jsonpath="{.webhooks[0].clientConfig.caBundle}" 2>/dev/null)" ]; do echo "Waiting for mutating webhook CA bundle..."; sleep 5; done'
	@echo "Waiting for webhook endpoints to be ready..."
	@for i in 1 2 3 4 5 6 7 8 9 10; do \
		if kubectl get endpoints -n logic-operator-system logic-operator-webhook-service -o jsonpath='{.subsets[0].addresses[0].ip}' 2>/dev/null | grep -q .; then \
			echo "Webhook endpoints are ready"; \
			break; \
		else \
			echo "Waiting for webhook endpoints (attempt $$i/10)..."; \
			sleep 3; \
		fi; \
	done
	@echo "E2E test infrastructure is ready!"

.PHONY: test-e2e
test-e2e: ## Run all E2E tests (requires setup-test-e2e to be run first)
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v

test-e2e-platform: ## Run ClusterLogicPlatform E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="ClusterLogicPlatform"

test-e2e-dbmigration: ## Run schema migration Job E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="schema migration Jobs"

test-e2e-runtime: ## Run LogicFlowRuntime E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="LogicFlowRuntime"

test-e2e-service: ## Run LogicFlowService E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="LogicFlowService"

test-e2e-traffic: ## Run LogicFlowService multi-version traffic splitting E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="multi-version traffic splitting"

test-e2e-webhook: ## Run webhook validation E2E tests
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="webhook"

test-e2e-custom: ## Run custom E2E test. Use TEST=<pattern> (e.g. TEST="DataIndex" or TEST="should capture workflow")
	E2E_CURL_IMAGE=$(CURL_IMG) KIND_CLUSTER=$(KIND_CLUSTER) go test -ldflags "$(VERSION_LDFLAGS)" -timeout 45m ./test/e2e/ -v -ginkgo.v -ginkgo.focus="$(TEST)"

.PHONY: cleanup-test-e2e
cleanup-test-e2e: ## Tear down the Kind cluster used for e2e tests
	@echo "Deleting Kind cluster '$(KIND_CLUSTER)'..."
	@$(KIND) delete cluster --name $(KIND_CLUSTER)

##@ Local Development (KIND)

KIND_DEV_CLUSTER ?= logic-operator-dev
CERT_MANAGER_VERSION ?= v1.16.3
CERT_MANAGER_URL ?= https://github.com/cert-manager/cert-manager/releases/download/$(CERT_MANAGER_VERSION)/cert-manager.yaml
INGRESS_NGINX_VERSION ?= v1.12.2
INGRESS_NGINX_URL ?= https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-$(INGRESS_NGINX_VERSION)/deploy/static/provider/kind/deploy.yaml

# E2E test images
CURL_IMG ?= curlimages/curl:8.12.1
QUARKUS_FLOW_RUNNER_MINIMAL_IMG ?= quay.io/quarkiverse/quarkus-flow-runner:$(QUARKUS_FLOW_RUNNER_VERSION)-minimal
QUARKUS_FLOW_RUNNER_STANDARD_IMG ?= quay.io/quarkiverse/quarkus-flow-runner:$(QUARKUS_FLOW_RUNNER_VERSION)-standard
QUARKUS_FLOW_RUNNER_IMG ?= $(QUARKUS_FLOW_RUNNER_STANDARD_IMG)
POSTGRES_VERSION ?= 16-alpine
POSTGRES_IMG ?= postgres:$(POSTGRES_VERSION)
DATA_INDEX_IMG ?= quay.io/kubesmarts/logic-data-index:$(DATA_INDEX_VERSION)-$(DATA_INDEX_IMAGE_FLAVOR)
DB_MIGRATOR_IMG ?= quay.io/kubesmarts/logic-db-migrator:$(DB_MIGRATOR_VERSION)
VECTOR_IMG ?= $(VECTOR_IMAGE)

.PHONY: kind-create
kind-create: ## Create a KIND cluster for local development.
	@command -v $(KIND) >/dev/null 2>&1 || { \
		echo "Kind is not installed. Please install Kind: https://kind.sigs.k8s.io/docs/user/quick-start/#installation"; \
		exit 1; \
	}
	@case "$$($(KIND) get clusters)" in \
		*"$(KIND_DEV_CLUSTER)"*) \
			echo "Kind cluster '$(KIND_DEV_CLUSTER)' already exists. Skipping creation." ;; \
		*) \
			echo "Creating Kind cluster '$(KIND_DEV_CLUSTER)'..."; \
			$(KIND) create cluster --name $(KIND_DEV_CLUSTER) --config hack/kind-config.yaml; \
			echo "Waiting for node to be Ready..."; \
            $(KUBECTL) wait --for=condition=Ready node --all --timeout=90s; \
			echo "Installing ingress-nginx..."; \
			$(KUBECTL) apply -f $(INGRESS_NGINX_URL); \
			echo "Waiting for ingress-nginx deployment to exist..."; \
            for i in $$(seq 1 30); do $(KUBECTL) get deployment -n ingress-nginx ingress-nginx-controller >/dev/null 2>&1 && break || sleep 2; done; \
			echo "Waiting for ingress-nginx to be ready..."; \
			$(KUBECTL) wait --namespace ingress-nginx --for=condition=ready pod --selector=app.kubernetes.io/component=controller --timeout=120s; \
			echo "Installing cert-manager $(CERT_MANAGER_VERSION)..."; \
			$(KUBECTL) apply -f $(CERT_MANAGER_URL); \
			echo "Waiting for cert-manager deployments to exist..."; \
            for i in $$(seq 1 30); do $(KUBECTL) get deployment -n cert-manager cert-manager >/dev/null 2>&1 && break || sleep 2; done; \
			echo "Waiting for cert-manager to be ready..."; \
			$(KUBECTL) wait --namespace cert-manager --for=condition=available deployment --all --timeout=180s; \
			echo "Loading quarkus-flow-runner (minimal) into KIND..."; \
			docker image inspect $(QUARKUS_FLOW_RUNNER_MINIMAL_IMG) >/dev/null 2>&1 || docker pull $(QUARKUS_FLOW_RUNNER_MINIMAL_IMG); \
			tools/load-kind-image.sh "$(KIND_DEV_CLUSTER)" "$(QUARKUS_FLOW_RUNNER_MINIMAL_IMG)" "$(KIND)"; \
			echo "Loading quarkus-flow-runner (standard) into KIND..."; \
			docker image inspect $(QUARKUS_FLOW_RUNNER_STANDARD_IMG) >/dev/null 2>&1 || docker pull $(QUARKUS_FLOW_RUNNER_STANDARD_IMG); \
			tools/load-kind-image.sh "$(KIND_DEV_CLUSTER)" "$(QUARKUS_FLOW_RUNNER_STANDARD_IMG)" "$(KIND)" ;; \
	esac

KIND_IMG ?= $(KIND_OPERATOR_IMG)

.PHONY: kind-build-gateway
kind-build-gateway: ## Build and load the configured gateway image into KIND.
	$(CONTAINER_TOOL) build -t $(GATEWAY_IMG) -f workflow-gateway/Dockerfile .
	$(KIND) load docker-image $(GATEWAY_IMG) --name $(KIND_DEV_CLUSTER)
	@echo "Workflow gateway image loaded into KIND cluster."

.PHONY: kind-deploy
kind-deploy: generate kustomize related-images ## Build, load, and deploy the operator into KIND.
	$(CONTAINER_TOOL) build $(VERSION_BUILD_ARGS) -t $(KIND_IMG) .
	$(KIND) load docker-image $(KIND_IMG) --name $(KIND_DEV_CLUSTER)
	cd config/manager && $(KUSTOMIZE) edit set image controller=$(KIND_IMG)
	$(MAKE) manifests
	$(KUSTOMIZE) build config/default | $(KUBECTL) apply --server-side -f -
	@echo "Waiting for operator deployment to be ready..."
	@$(KUBECTL) wait --namespace logic-operator-system --for=condition=available deployment --all --timeout=120s
	@echo "Operator deployed successfully."

.PHONY: kind-demo
kind-demo: kind-build-gateway ## Apply the gateway-backed hello workflow sample.
	$(KUBECTL) delete logicflowservice hello-world -n default --ignore-not-found=true
	$(KUBECTL) apply -k config/samples/
	@echo "Sample CRs applied. The gateway ingress is the public workflow endpoint."
	@echo "Check status with:"
	@echo "  kubectl get clusterlogicplatforms,logicflowruntimes,logicflowdefinitions"
	@echo ""
	@echo "Call the synchronous hello workflow through the gateway ingress:"
	@echo "  curl -X POST http://gateway.lvh.me/v1/runtime/default/hello-world/1.0.0/sync -H 'Content-Type: application/json' -d '{\"name\":\"World\"}'"

.PHONY: kind-undemo
kind-undemo: ## Remove sample CRs from the KIND cluster.
	$(KUBECTL) delete -k config/samples/ --ignore-not-found=true
	$(KUBECTL) delete logicflowservice hello-world -n default --ignore-not-found=true

.PHONY: kind-delete
kind-delete: ## Delete the KIND development cluster.
	$(KIND) delete cluster --name $(KIND_DEV_CLUSTER)

.PHONY: lint
lint: golangci-lint ## Run golangci-lint linter
	$(GOLANGCI_LINT) run
	cd workflow-gateway && $(GOLANGCI_LINT) run

.PHONY: lint-fix
lint-fix: golangci-lint ## Run golangci-lint linter and perform fixes
	$(GOLANGCI_LINT) run --fix
	cd workflow-gateway && $(GOLANGCI_LINT) run --fix

.PHONY: lint-config
lint-config: golangci-lint ## Verify golangci-lint linter configuration
	$(GOLANGCI_LINT) config verify
	cd workflow-gateway && $(GOLANGCI_LINT) config verify

##@ Build

.PHONY: build
build: docs-versions manifests generate fmt vet ## Build manager binary.
	go build -ldflags "$(VERSION_LDFLAGS)" -o bin/manager cmd/main.go

.PHONY: build-gateway
build-gateway: ## Build workflow gateway binary.
	mkdir -p bin
	cd workflow-gateway && CGO_ENABLED=0 go build -a -o ../bin/workflow-gateway cmd/main.go

.PHONY: run
run: manifests generate fmt vet ## Run a controller from your host.
	go run -ldflags "$(VERSION_LDFLAGS)" ./cmd/main.go

# If you wish to build the manager image targeting other platforms you can use the --platform flag.
# (i.e. docker build --platform linux/arm64). However, you must enable docker buildKit for it.
# More info: https://docs.docker.com/develop/develop-images/build_enhancements/
.PHONY: docker-build
docker-build: ## Build docker image with the manager.
	$(CONTAINER_TOOL) build $(VERSION_BUILD_ARGS) -t ${IMG} .

.PHONY: docker-push
docker-push: ## Push docker image with the manager.
	$(CONTAINER_TOOL) push ${IMG}

.PHONY: docker-build-gateway
docker-build-gateway: ## Build docker image with the workflow gateway.
	$(CONTAINER_TOOL) build -t ${GATEWAY_IMG} -f workflow-gateway/Dockerfile .

.PHONY: docker-push-gateway
docker-push-gateway: ## Push docker image with the workflow gateway.
	$(CONTAINER_TOOL) push ${GATEWAY_IMG}

# PLATFORMS defines the target platforms for the manager image be built to provide support to multiple
# architectures. (i.e. make docker-buildx IMG=myregistry/mypoperator:0.0.1). To use this option you need to:
# - be able to use docker buildx. More info: https://docs.docker.com/build/buildx/
# - have enabled BuildKit. More info: https://docs.docker.com/develop/develop-images/build_enhancements/
# - be able to push the image to your registry (i.e. if you do not set a valid value via IMG=<myregistry/image:<tag>> then the export will fail)
# To adequately provide solutions that are compatible with multiple platforms, you should consider using this option.
PLATFORMS ?= linux/arm64,linux/amd64,linux/s390x,linux/ppc64le
.PHONY: docker-buildx
docker-buildx: ## Build and push docker image for the manager for cross-platform support
	# copy existing Dockerfile and insert --platform=${BUILDPLATFORM} into Dockerfile.cross, and preserve the original Dockerfile
	sed -e '1 s/\(^FROM\)/FROM --platform=\$$\{BUILDPLATFORM\}/; t' -e ' 1,// s//FROM --platform=\$$\{BUILDPLATFORM\}/' Dockerfile > Dockerfile.cross
	- $(CONTAINER_TOOL) buildx create --name logic-operator-builder
	$(CONTAINER_TOOL) buildx use logic-operator-builder
	- $(CONTAINER_TOOL) buildx build $(VERSION_BUILD_ARGS) --push --platform=$(PLATFORMS) --tag ${IMG} -f Dockerfile.cross .
	- $(CONTAINER_TOOL) buildx rm logic-operator-builder
	rm Dockerfile.cross

.PHONY: docker-buildx-gateway
docker-buildx-gateway: ## Build and push docker image for the workflow gateway for cross-platform support
	# copy existing Dockerfile and insert --platform=${BUILDPLATFORM} into Dockerfile.cross, and preserve the original Dockerfile
	sed -e '1 s/\(^FROM\)/FROM --platform=\$$\{BUILDPLATFORM\}/; t' -e ' 1,// s//FROM --platform=\$$\{BUILDPLATFORM\}/' workflow-gateway/Dockerfile > workflow-gateway/Dockerfile.cross
	- $(CONTAINER_TOOL) buildx create --name logic-operator-gateway-builder
	$(CONTAINER_TOOL) buildx use logic-operator-gateway-builder
	- $(CONTAINER_TOOL) buildx build --push --platform=$(PLATFORMS) --tag ${GATEWAY_IMG} -f workflow-gateway/Dockerfile.cross .
	- $(CONTAINER_TOOL) buildx rm logic-operator-gateway-builder
	rm workflow-gateway/Dockerfile.cross

.PHONY: build-installer
build-installer: manifests generate kustomize related-images ## Generate a consolidated YAML with CRDs and deployment.
	mkdir -p dist
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default > dist/install.yaml

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif

.PHONY: install
install: manifests kustomize ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build config/crd | $(KUBECTL) apply --server-side -f -

.PHONY: uninstall
uninstall: manifests kustomize ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	$(KUSTOMIZE) build config/crd | $(KUBECTL) delete --ignore-not-found=$(ignore-not-found) -f -

.PHONY: deploy
deploy: manifests kustomize related-images ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUSTOMIZE) build config/default | $(KUBECTL) apply --server-side -f -

.PHONY: undeploy
undeploy: kustomize ## Undeploy controller from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	$(KUSTOMIZE) build config/default | $(KUBECTL) delete --ignore-not-found=$(ignore-not-found) -f -

##@ Dependencies

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

## Tool Binaries
KUBECTL ?= kubectl
KIND ?= kind
KUSTOMIZE ?= $(LOCALBIN)/kustomize
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
ENVTEST ?= $(LOCALBIN)/setup-envtest
GOLANGCI_LINT = $(LOCALBIN)/golangci-lint

## Tool Versions
KUSTOMIZE_VERSION ?= v5.6.0
## https://github.com/kubernetes-sigs/controller-tools/releases
CONTROLLER_TOOLS_VERSION ?= v0.21.0
#ENVTEST_VERSION is the version of controller-runtime release branch to fetch the envtest setup script (i.e. release-0.20)
ENVTEST_VERSION ?= $(shell go list -m -f "{{ .Version }}" sigs.k8s.io/controller-runtime | awk -F'[v.]' '{printf "release-%d.%d", $$2, $$3}')
#ENVTEST_K8S_VERSION is the version of Kubernetes to use for setting up ENVTEST binaries (i.e. 1.31)
ENVTEST_K8S_VERSION ?= $(shell go list -m -f "{{ .Version }}" k8s.io/api | awk -F'[v.]' '{printf "1.%d", $$3}')
GOLANGCI_LINT_VERSION ?= v2.12.2

.PHONY: kustomize
kustomize: $(KUSTOMIZE) ## Download kustomize locally if necessary.
$(KUSTOMIZE): $(LOCALBIN)
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN) ## Download controller-gen locally if necessary.
$(CONTROLLER_GEN): $(LOCALBIN)
	$(call go-install-tool,$(CONTROLLER_GEN),sigs.k8s.io/controller-tools/cmd/controller-gen,$(CONTROLLER_TOOLS_VERSION))

.PHONY: setup-envtest
setup-envtest: envtest ## Download the binaries required for ENVTEST in the local bin directory.
	@echo "Setting up envtest binaries for Kubernetes version $(ENVTEST_K8S_VERSION)..."
	@$(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path || { \
		echo "Error: Failed to set up envtest binaries for version $(ENVTEST_K8S_VERSION)."; \
		exit 1; \
	}

.PHONY: envtest
envtest: $(ENVTEST) ## Download setup-envtest locally if necessary.
$(ENVTEST): $(LOCALBIN)
	$(call go-install-tool,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest,$(ENVTEST_VERSION))

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT) ## Download golangci-lint locally if necessary.
$(GOLANGCI_LINT): $(LOCALBIN)
	$(call go-install-tool,$(GOLANGCI_LINT),github.com/golangci/golangci-lint/v2/cmd/golangci-lint,$(GOLANGCI_LINT_VERSION))

# go-install-tool will 'go install' any package with custom target and name of binary, if it doesn't exist
# $1 - target path with name of binary
# $2 - package url which can be installed
# $3 - specific version of package
define go-install-tool
@[ -f "$(1)-$(3)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f $(1) || true ;\
GOBIN=$(LOCALBIN) go install $${package} ;\
mv $(1) $(1)-$(3) ;\
} ;\
ln -sf $(1)-$(3) $(1)
endef

.PHONY: operator-sdk
OPERATOR_SDK ?= $(LOCALBIN)/operator-sdk
operator-sdk: ## Download operator-sdk locally if necessary.
ifeq (,$(wildcard $(OPERATOR_SDK)))
ifeq (, $(shell which operator-sdk 2>/dev/null))
	@{ \
	set -e ;\
	mkdir -p $(dir $(OPERATOR_SDK)) ;\
	OS=$(shell go env GOOS) && ARCH=$(shell go env GOARCH) && \
	curl -sSLo $(OPERATOR_SDK) https://github.com/operator-framework/operator-sdk/releases/download/$(OPERATOR_SDK_VERSION)/operator-sdk_$${OS}_$${ARCH} ;\
	chmod +x $(OPERATOR_SDK) ;\
	}
else
OPERATOR_SDK = $(shell which operator-sdk)
endif
endif

# RELATED_IMAGES maps each RELATED_IMAGE_* variable of the manager Deployment to its default image.
# Values derive from versions.mk and must equal the Go fallbacks in api/version (checked by api/v1 tests).
# OLM releases substitute digest-pinned references; the operator only reads them and never parses versions.
RELATED_IMAGES = \
	RELATED_IMAGE_LOGIC_DATA_INDEX=$(DATA_INDEX_IMG) \
	RELATED_IMAGE_WORKFLOW_GATEWAY=$(GATEWAY_IMG) \
	RELATED_IMAGE_LOGIC_DB_MIGRATOR=$(DB_MIGRATOR_IMG) \
	RELATED_IMAGE_VECTOR=$(VECTOR_IMG) \
	RELATED_IMAGE_LOGIC_FLOW_RUNNER_MINIMAL=$(QUARKUS_FLOW_RUNNER_MINIMAL_IMG) \
	RELATED_IMAGE_LOGIC_FLOW_RUNNER_STANDARD=$(QUARKUS_FLOW_RUNNER_STANDARD_IMG)

.PHONY: related-images
related-images: ## Refresh the RELATED_IMAGE_* env values in config/manager/manager.yaml from versions.mk.
	@for pair in $(RELATED_IMAGES); do \
		name=$${pair%%=*}; value=$${pair#*=}; \
		sed -i.bak "/- name: $$name\$$/{n;s|value: .*|value: $$value|;}" config/manager/manager.yaml; \
	done; rm -f config/manager/manager.yaml.bak

.PHONY: bundle
bundle: manifests kustomize operator-sdk related-images ## Generate bundle manifests and metadata, then validate generated files.
	$(OPERATOR_SDK) generate kustomize manifests -q
	cd config/manager && $(KUSTOMIZE) edit set image controller=$(IMG)
	$(KUSTOMIZE) build config/manifests | $(OPERATOR_SDK) generate bundle $(BUNDLE_GEN_FLAGS)
	$(OPERATOR_SDK) bundle validate ./bundle

.PHONY: bundle-build
bundle-build: ## Build the bundle image.
	$(CONTAINER_TOOL) build -f bundle.Dockerfile -t $(BUNDLE_IMG) .

.PHONY: bundle-push
bundle-push: ## Push the bundle image.
	$(MAKE) docker-push IMG=$(BUNDLE_IMG)

.PHONY: opm
OPM = $(LOCALBIN)/opm
opm: ## Download opm locally if necessary.
ifeq (,$(wildcard $(OPM)))
ifeq (,$(shell which opm 2>/dev/null))
	@{ \
	set -e ;\
	mkdir -p $(dir $(OPM)) ;\
	OS=$(shell go env GOOS) && ARCH=$(shell go env GOARCH) && \
	curl -sSLo $(OPM) https://github.com/operator-framework/operator-registry/releases/download/v1.55.0/$${OS}-$${ARCH}-opm ;\
	chmod +x $(OPM) ;\
	}
else
OPM = $(shell which opm)
endif
endif

# A comma-separated list of bundle images (e.g. make catalog-build BUNDLE_IMGS=example.com/operator-bundle:v0.1.0,example.com/operator-bundle:v0.2.0).
# These images MUST exist in a registry and be pull-able.
BUNDLE_IMGS ?= $(BUNDLE_IMG)

# The image tag given to the resulting catalog image (e.g. make catalog-build CATALOG_IMG=example.com/operator-catalog:v0.2.0).
CATALOG_IMG ?= $(IMAGE_TAG_BASE)-catalog:v$(OPERATOR_VERSION)

# Set CATALOG_BASE_IMG to an existing catalog image tag to add $BUNDLE_IMGS to that image.
ifneq ($(origin CATALOG_BASE_IMG), undefined)
FROM_INDEX_OPT := --from-index $(CATALOG_BASE_IMG)
endif

# Build a catalog image by adding bundle images to an empty catalog using the operator package manager tool, 'opm'.
# This recipe invokes 'opm' in 'semver' bundle add mode. For more information on add modes, see:
# https://github.com/operator-framework/community-operators/blob/7f1438c/docs/packaging-operator.md#updating-your-existing-operator
.PHONY: catalog-build
catalog-build: opm ## Build a catalog image.
	$(OPM) index add --container-tool $(CONTAINER_TOOL) --mode semver --tag $(CATALOG_IMG) --bundles $(BUNDLE_IMGS) $(FROM_INDEX_OPT)

# Push the catalog image.
.PHONY: catalog-push
catalog-push: ## Push a catalog image.
	$(MAKE) docker-push IMG=$(CATALOG_IMG)

# Vector Config Recipes
.PHONY: sync-configs
sync-configs: ## Sync Vector configs from the logic-apps ref pinned in versions.mk (LOGIC_APPS_REF).
	@echo "Resolving logic-apps ref $(LOGIC_APPS_REF)..."
	@REV=$$(git ls-remote $(LOGIC_APPS_REPO) "refs/tags/$(LOGIC_APPS_REF)" "refs/tags/$(LOGIC_APPS_REF)^{}" "refs/heads/$(LOGIC_APPS_REF)" | awk 'END {print $$1}'); \
	REV=$${REV:-$(LOGIC_APPS_REF)}; \
	echo "Using logic-apps revision $$REV"; \
	go get github.com/kubesmarts/logic-apps/data-index/collectors@$$REV
	@echo "Syncing data-index configs from Go module..."
	@mkdir -p internal/controller/configs
	@MODPATH=$$(go list -m -f '{{.Dir}}' github.com/kubesmarts/logic-apps/data-index/collectors 2>/dev/null); \
	if [ -z "$$MODPATH" ]; then \
		echo "ERROR: Module github.com/kubesmarts/logic-apps/data-index/collectors not found"; \
		echo "Run: go mod download"; \
		exit 1; \
	fi; \
	rm -rf internal/controller/configs/vector; \
	cp -r $$MODPATH/vector internal/controller/configs/; \
	chmod -R u+w internal/controller/configs/vector; \
	echo "✓ Configs synced from $$MODPATH/vector"
	go mod tidy
