package controller

const (
	WorkflowMountPath = "/deployments/workflows"

	LeaseMemberNameFmt = "flow-pool-member-%s-%02d"
	LeaseDuration      = int32(30)
	// LeaseRenewSchedulingInterval is ISO-8601 format
	LeaseRenewSchedulingInterval = "10s"
	// LeaseAcquireTimeoutDuration is Java duration
	LeaseAcquireTimeoutDuration = "30S"

	LabelDurablePool     = "io.quarkiverse.flow.durable.k8s/pool"
	LabelDurableIsLeader = "io.quarkiverse.flow.durable.k8s/is-leader"

	DurableComponentValue = "durable"
	DurableManagedByValue = "quarkus-flow"

	ClusterRoleDurable = "logic-operator-logic-flow-runtime-durable"
)
