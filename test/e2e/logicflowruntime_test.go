package e2e

import (
	"fmt"
	"os/exec"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kubesmarts/logic-operator/api/version"
	"github.com/kubesmarts/logic-operator/test/utils"
)

const testRuntimeName = "hello-runtime"
const testDefinitionName = "hello-world-v1-0-0"

func logicFlowRuntimeLifecycleTests() {
	Context("LogicFlowRuntime minimal lifecycle", Ordered, func() {
		BeforeAll(func() {
			By("applying the sample ephemeral LogicFlowRuntime")
			cmd := exec.Command("kubectl", "apply", "-f", "config/samples/logic_v1_logicflowruntime.yaml", "-n", namespace)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create LogicFlowRuntime")
		})

		AfterAll(func() {
			By("deleting the LogicFlowDefinition CR")
			cmd := exec.Command("kubectl", "delete", "logicflowdefinition",
				testDefinitionName, "-n", namespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)

			By("deleting the LogicFlowRuntime CR")
			cmd = exec.Command("kubectl", "delete", "logicflowruntime",
				testRuntimeName, "-n", namespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)

			By("cleaning up the curl-workflow pod")
			cmd = exec.Command("kubectl", "delete", "pod", "curl-workflow",
				"-n", namespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)
		})

		It("should create a Deployment for the runtime", func() {
			verifyDeployment := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "deployment",
					testRuntimeName, "-n", namespace,
					"-o", "jsonpath={.status.availableReplicas}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("1"), "Deployment should have 1 available replica")
			}
			Eventually(verifyDeployment, 3*time.Minute).Should(Succeed())
		})

		It("should create a Service for the runtime", func() {
			cmd := exec.Command("kubectl", "get", "service",
				testRuntimeName, "-n", namespace,
				"-o", "jsonpath={.spec.ports[0].port}")
			output, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(output).To(Equal("80"), "Service should expose port 80")
		})

		It("should have a Running pod with the minimal runner image", func() {
			verifyPod := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "pods",
					"-l", fmt.Sprintf("app.kubernetes.io/name=%s", testRuntimeName),
					"-n", namespace,
					"-o", "jsonpath={.items[0].status.phase}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("Running"))
			}
			Eventually(verifyPod).Should(Succeed())

			cmd := exec.Command("kubectl", "get", "pods",
				"-l", fmt.Sprintf("app.kubernetes.io/name=%s", testRuntimeName),
				"-n", namespace,
				"-o", "jsonpath={.items[0].spec.containers[0].image}")
			output, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(output).To(ContainSubstring("quarkus-flow-runner"))
			Expect(output).To(ContainSubstring("minimal"))
		})

		It("should label the workload and record the observed image in status", func() {
			const (
				operatorVersionLabel = "logic.kubesmarts.org/operator-version"
				versionLabel         = "app.kubernetes.io/version"
				componentLabel       = "app.kubernetes.io/component"
				partOfLabel          = "app.kubernetes.io/part-of"
			)
			objectLabels := map[string]string{
				componentLabel:                 "runner",
				versionLabel:                   version.GetQuarkusFlowRunnerVersion(),
				operatorVersionLabel:           version.GetOperatorVersion(),
				"app.kubernetes.io/name":       testRuntimeName,
				"app.kubernetes.io/managed-by": "logic-operator",
			}
			podLabels := map[string]string{
				componentLabel:                 "runner",
				versionLabel:                   version.GetQuarkusFlowRunnerVersion(),
				"app.kubernetes.io/name":       testRuntimeName,
				"app.kubernetes.io/managed-by": "logic-operator",
			}

			By("verifying the Deployment and Service metadata labels")
			Eventually(func(g Gomega) {
				expectLabels(g, ".metadata.labels", objectLabels, []string{partOfLabel}, "deployment", testRuntimeName, "-n", namespace)
				expectLabels(g, ".metadata.labels", objectLabels, []string{partOfLabel}, "service", testRuntimeName, "-n", namespace)
			}).Should(Succeed())

			By("verifying the pod template and the running pod do not carry the operator version")
			Eventually(func(g Gomega) {
				expectLabels(g, ".spec.template.metadata.labels", podLabels, []string{operatorVersionLabel, partOfLabel},
					"deployment", testRuntimeName, "-n", namespace)
				expectLabels(g, ".items[0].metadata.labels", podLabels, []string{operatorVersionLabel, partOfLabel},
					"pods", "-l", "app.kubernetes.io/name="+testRuntimeName, "-n", namespace)
			}).Should(Succeed())

			By("verifying the LogicFlowRuntime CR only gets the operator version and keeps its user labels")
			Eventually(func(g Gomega) {
				// The sample CR carries managed-by=kustomize; the operator must leave it untouched.
				expectLabels(g, ".metadata.labels", map[string]string{
					operatorVersionLabel:           version.GetOperatorVersion(),
					"app.kubernetes.io/managed-by": "kustomize",
				}, []string{versionLabel, componentLabel, partOfLabel}, "logicflowruntime", testRuntimeName, "-n", namespace)
			}).Should(Succeed())

			By("verifying the status records the deployed image and its digest")
			Eventually(func(g Gomega) {
				deployed, err := kubectlJSONPath("{.spec.template.spec.containers[0].image}", "deployment", testRuntimeName, "-n", namespace)
				g.Expect(err).NotTo(HaveOccurred())
				recorded, err := kubectlJSONPath("{.status.image}", "logicflowruntime", testRuntimeName, "-n", namespace)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(recorded).To(Equal(deployed))
				digest, err := kubectlJSONPath("{.status.imageDigest}", "logicflowruntime", testRuntimeName, "-n", namespace)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(digest).To(MatchRegexp(`^sha256:[a-f0-9]{64}$`))
			}, 3*time.Minute).Should(Succeed())
		})

		It("should reach Ready phase in status", func() {
			verifyStatus := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "logicflowruntime",
					testRuntimeName, "-n", namespace,
					"-o", "jsonpath={.status.phase}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("Ready"))
			}
			Eventually(verifyStatus, 3*time.Minute).Should(Succeed())
		})

		It("should mount a LogicFlowDefinition's ConfigMap after definition is applied", func() {
			By("applying a LogicFlowDefinition CR")
			cmd := exec.Command("kubectl", "apply", "-f", "config/samples/logic_v1_logicflowdefinition.yaml", "-n", namespace)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create LogicFlowDefinition")

			By("verifying the ConfigMap is created")
			verifyCM := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "configmap",
					"-l", fmt.Sprintf("logic.kubesmarts.org/runtime-ref=%s", testRuntimeName),
					"-n", namespace,
					"-o", "jsonpath={.items[0].metadata.name}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).NotTo(BeEmpty(), "ConfigMap should exist")
			}
			Eventually(verifyCM).Should(Succeed())

			By("waiting for the Deployment rollout with the ConfigMap volume")
			verifyVolume := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "deployment",
					testRuntimeName, "-n", namespace,
					"-o", "jsonpath={.spec.template.spec.volumes[*].name}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(ContainSubstring("lfd-"), "ConfigMap volume should be mounted")
			}
			Eventually(verifyVolume).Should(Succeed())

			By("waiting for the new pod to be running")
			verifyNewPod := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "pods",
					"-l", fmt.Sprintf("app.kubernetes.io/name=%s", testRuntimeName),
					"-n", namespace,
					"-o", "jsonpath={.items[0].status.phase}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("Running"))
			}
			Eventually(verifyNewPod, 3*time.Minute).Should(Succeed())

			By("dumping runner pod logs for diagnostics")
			cmd = exec.Command("kubectl", "logs",
				"-l", fmt.Sprintf("app.kubernetes.io/name=%s", testRuntimeName),
				"-n", namespace, "--tail=50")
			logs, err := utils.Run(cmd)
			if err == nil {
				_, _ = fmt.Fprintf(GinkgoWriter, "Runner pod logs:\n%s\n", logs)
			}
		})

		It("should have the workflow registered in the runner", func() {
			By("querying the definitions API until the workflow is listed")
			verifyDefinition := func(g Gomega) {
				cmd := exec.Command("kubectl", "exec",
					"-n", namespace,
					fmt.Sprintf("deployment/%s", testRuntimeName), "--",
					"curl", "-sf", "http://localhost:8080/q/flow/definitions")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(ContainSubstring("hello-world"),
					"Workflow should be registered in the runner")
			}
			Eventually(verifyDefinition, 3*time.Minute).Should(Succeed())

			By("waiting for the LogicFlowDefinition Ready condition")
			verifyDefinitionReady := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "logicflowdefinition",
					testDefinitionName, "-n", namespace,
					"-o", "jsonpath={.status.conditions[?(@.type=='Ready')].status}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("True"), "Definition Ready condition should be True")
			}
			Eventually(verifyDefinitionReady, 3*time.Minute, 5*time.Second).Should(Succeed())
		})

		It("should execute the hello-world workflow via the runner API", func() {
			var cmd *exec.Cmd
			By("creating a curl pod to invoke the workflow")
			curlPodName := "curl-workflow"
			svcURL := fmt.Sprintf("http://%s.%s.svc:80/q/flow/exec/%s/hello-world/sync",
				testRuntimeName, namespace, namespace)
			curlArgs := "curl -s --retry 5 --retry-delay 3 --retry-all-errors" +
				" -X POST -H 'Content-Type: application/json'" +
				` -d '{"name":"world"}' '` + svcURL + `'`
			_, err := utils.RunCurlPod(curlPodName, namespace, curlArgs)
			Expect(err).NotTo(HaveOccurred(), "Failed to create curl-workflow pod")

			By("waiting for the curl pod to complete")
			verifyCurl := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "pod", curlPodName,
					"-o", "jsonpath={.status.phase}", "-n", namespace)
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("Succeeded"), "curl pod should complete successfully")
			}
			Eventually(verifyCurl, 2*time.Minute).Should(Succeed())

			By("checking the workflow response")
			cmd = exec.Command("kubectl", "logs", curlPodName, "-n", namespace)
			output, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to get curl-workflow logs")
			_, _ = fmt.Fprintf(GinkgoWriter, "Workflow response:\n%s\n", output)
			Expect(output).To(ContainSubstring("Hi, world!"), "Workflow output should contain the greeting")

			By("cleaning up the curl pod")
			cmd = exec.Command("kubectl", "delete", "pod", curlPodName,
				"-n", namespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)
		})

		It("should clean up child resources on deletion", func() {
			By("deleting the LogicFlowDefinition CR")
			cmd := exec.Command("kubectl", "delete", "logicflowdefinition",
				testDefinitionName, "-n", namespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)

			By("deleting the LogicFlowRuntime CR")
			cmd = exec.Command("kubectl", "delete", "logicflowruntime",
				testRuntimeName, "-n", namespace, "--wait=true", "--timeout=60s")
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to delete LogicFlowRuntime")

			By("verifying the Deployment is garbage collected")
			verifyGC := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "deployment",
					testRuntimeName, "-n", namespace)
				_, err := utils.Run(cmd)
				g.Expect(err).To(HaveOccurred(), "Deployment should be deleted")
			}
			Eventually(verifyGC).Should(Succeed())

			By("verifying the Service is garbage collected")
			verifyServiceGC := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "service",
					testRuntimeName, "-n", namespace)
				_, err := utils.Run(cmd)
				g.Expect(err).To(HaveOccurred(), "Service should be deleted")
			}
			Eventually(verifyServiceGC).Should(Succeed())
		})
	})
}
