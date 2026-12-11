// Licensed to the Apache Software Foundation (ASF) under one
// or more contributor license agreements.  See the NOTICE file
// distributed with this work for additional information
// regarding copyright ownership.  The ASF licenses this file
// to you under the Apache License, Version 2.0 (the
// "License"); you may not use this file except in compliance
// with the License.  You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package version

import "fmt"

const (
	// DataIndexImageFlavor is the packaging flavor suffix of the Data Index image tag.
	// It is not part of the semantic version.
	DataIndexImageFlavor = "postgresql"

	dataIndexRepository       = "quay.io/kubesmarts/logic-data-index"
	workflowGatewayRepository = "quay.io/kubesmarts/workflow-gateway"
	dbMigratorRepository      = "quay.io/kubesmarts/logic-db-migrator"
	flowRunnerRepository      = "quay.io/quarkiverse/quarkus-flow-runner"
)

// These values are populated by the Go linker from versions.mk. Keep defaults
// useful for builds that bypass the Makefile, but don't use them for releases.
var (
	gitCommit                = "unknown"
	operatorVersion          = "unknown"
	workflowGatewayVersion   = "unknown"
	dataIndexVersion         = "unknown"
	quarkusFlowRunnerVersion = "unknown"
	dbMigratorVersion        = "unknown"
	vectorVersion            = "unknown"
	vectorImage              = "unknown"
)

// GetGitCommit gets the source revision used to build the operator.
func GetGitCommit() string {
	return gitCommit
}

// GetOperatorVersion gets the current operator release version.
func GetOperatorVersion() string {
	return operatorVersion
}

// GetWorkflowGatewayVersion gets the workflow-gateway image version bundled
// with this operator release.
func GetWorkflowGatewayVersion() string {
	return workflowGatewayVersion
}

// GetDataIndexVersion gets the Data Index image version bundled with this
// operator release.
func GetDataIndexVersion() string {
	return dataIndexVersion
}

// GetQuarkusFlowRunnerVersion gets the Quarkus Flow runner image version
// bundled with this operator release.
func GetQuarkusFlowRunnerVersion() string {
	return quarkusFlowRunnerVersion
}

// GetDBMigratorVersion gets the logic-db-migrator image version bundled with
// this operator release.
func GetDBMigratorVersion() string {
	return dbMigratorVersion
}

// GetVectorVersion gets the Vector version bundled with this operator release.
func GetVectorVersion() string {
	return vectorVersion
}

// GetVectorImage gets the default Vector image reference. It is an explicit
// value linked from versions.mk, not derived from the Vector version.
func GetVectorImage() string {
	return vectorImage
}

// DefaultDataIndexFallbackImage is the Data Index image used when RELATED_IMAGE_LOGIC_DATA_INDEX is unset.
func DefaultDataIndexFallbackImage() string {
	return fmt.Sprintf("%s:%s-%s", dataIndexRepository, dataIndexVersion, DataIndexImageFlavor)
}

// DefaultWorkflowGatewayFallbackImage is the Workflow Gateway image used when RELATED_IMAGE_WORKFLOW_GATEWAY is unset.
func DefaultWorkflowGatewayFallbackImage() string {
	return fmt.Sprintf("%s:%s", workflowGatewayRepository, workflowGatewayVersion)
}

// DefaultVectorFallbackImage is the Vector image used when RELATED_IMAGE_VECTOR is unset.
func DefaultVectorFallbackImage() string {
	return GetVectorImage()
}

// DefaultDBMigratorFallbackImage is the DB migrator image used when RELATED_IMAGE_LOGIC_DB_MIGRATOR is unset.
func DefaultDBMigratorFallbackImage() string {
	return fmt.Sprintf("%s:%s", dbMigratorRepository, dbMigratorVersion)
}

// DefaultFlowRunnerMinimalFallbackImage is the minimal runner image used when RELATED_IMAGE_LOGIC_FLOW_RUNNER_MINIMAL is unset.
func DefaultFlowRunnerMinimalFallbackImage() string {
	return fmt.Sprintf("%s:%s-minimal", flowRunnerRepository, quarkusFlowRunnerVersion)
}

// DefaultFlowRunnerStandardFallbackImage is the standard runner image used when RELATED_IMAGE_LOGIC_FLOW_RUNNER_STANDARD is unset.
func DefaultFlowRunnerStandardFallbackImage() string {
	return fmt.Sprintf("%s:%s-standard", flowRunnerRepository, quarkusFlowRunnerVersion)
}
