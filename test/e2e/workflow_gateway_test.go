package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kubesmarts/logic-operator/api/version"
	"github.com/kubesmarts/logic-operator/test/utils"
)

func workflowGatewayTests() {
	const testNamespace = "e2e-gateway-test"
	const gatewayHost = "gateway.lvh.me"

	var _ = Context("WorkflowGateway", Ordered, func() {
		BeforeAll(func() {
			By("creating test namespace")
			cmd := exec.Command("kubectl", "create", "namespace", testNamespace)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create test namespace")

			By("creating ClusterLogicPlatform with gateway enabled")
			lpYAML := fmt.Sprintf(`
apiVersion: logic.kubesmarts.org/v1
kind: ClusterLogicPlatform
metadata:
  name: gateway-test-platform
spec:
  targetNamespace: %s
  gateway:
    application:
      image: quay.io/kubesmarts/workflow-gateway:%s
    ingress:
      enabled: true
      host: %s
`, testNamespace, version.GetWorkflowGatewayVersion(), gatewayHost)

			cmd = exec.Command("kubectl", "apply", "-f", "-")
			cmd.Stdin = bytes.NewReader([]byte(lpYAML))
			_, err = utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create ClusterLogicPlatform")

			By("waiting for gateway Deployment to be ready")
			verifyGatewayReady := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "deployment",
					"gateway-test-platform-workflow-gateway",
					"-n", testNamespace,
					"-o", "jsonpath={.status.conditions[?(@.type==\"Available\")].status}")
				output, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).To(Equal("True"), "Gateway deployment not yet ready")
			}
			Eventually(verifyGatewayReady, 2*time.Minute, 5*time.Second).Should(Succeed())

			By("verifying gateway Service exposes port 80")
			cmd = exec.Command("kubectl", "get", "service",
				"gateway-test-platform-workflow-gateway",
				"-n", testNamespace,
				"-o", "jsonpath={.spec.ports[0].port}")
			output, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(output).To(Equal("80"), "Gateway service should expose port 80")

			By("creating LogicFlowRuntime")
			runtimeYAML := fmt.Sprintf(`
apiVersion: logic.kubesmarts.org/v1
kind: LogicFlowRuntime
metadata:
  name: gateway-test-runtime
  namespace: %s
spec:
  replicas: 1
`, testNamespace)

			cmd = exec.Command("kubectl", "apply", "-f", "-")
			cmd.Stdin = bytes.NewReader([]byte(runtimeYAML))
			_, err = utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create LogicFlowRuntime")

			By("creating sleepy workflow definition")
			defYAML := fmt.Sprintf(`
apiVersion: logic.kubesmarts.org/v1
kind: LogicFlowDefinition
metadata:
  name: e2e-gateway-sleepy-v1-0-0
  namespace: %s
spec:
  runtimeRef:
    name: gateway-test-runtime
  flow:
    document:
      dsl: "1.0.0"
      namespace: e2e
      name: sleepy-workflow
      version: "1.0.0"
    do:
      - greet:
          set:
            message: '${ "Hello from gateway! Sleeping 30s..." }'
      - nap:
          wait:
            seconds: 30
      - wake:
          set:
            message: "Workflow complete"
`, testNamespace)

			cmd = exec.Command("kubectl", "apply", "-f", "-")
			cmd.Stdin = bytes.NewReader([]byte(defYAML))
			_, err = utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to create LogicFlowDefinition")
		})

		AfterAll(func() {
			By("deleting the ClusterLogicPlatform")
			cmd := exec.Command("kubectl", "delete", "clusterlogicplatform", "gateway-test-platform", "--ignore-not-found")
			_, _ = utils.Run(cmd)
			Eventually(func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "clusterlogicplatform", "gateway-test-platform")
				_, err := utils.Run(cmd)
				g.Expect(err).To(HaveOccurred())
			}).WithTimeout(2 * time.Minute).Should(Succeed())

			By("cleaning up test namespace")
			cmd = exec.Command("kubectl", "delete", "namespace", testNamespace, "--ignore-not-found")
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred(), "Failed to delete test namespace")
		})

		It("should route workflow execution through gateway and support suspend/resume lifecycle", func() {
			const gatewayURL = "http://" + gatewayHost
			httpClient := &http.Client{Timeout: 10 * time.Second}

			By("waiting for the workflow to appear in the gateway catalog")
			verifyWorkflowRoute := func(g Gomega) {
				resp, err := httpClient.Get(gatewayURL + "/v1/definitions")
				if err != nil {
					g.Expect(err).NotTo(HaveOccurred())
					return
				}
				defer func() { _ = resp.Body.Close() }()
				if resp.StatusCode != http.StatusOK {
					g.Expect(resp.StatusCode).To(Equal(http.StatusOK))
					return
				}

				var routes []struct {
					Namespace string `json:"namespace"`
					Name      string `json:"name"`
					Version   string `json:"version"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&routes); err != nil {
					g.Expect(err).NotTo(HaveOccurred())
					return
				}
				found := false
				for _, route := range routes {
					if route.Namespace == testNamespace && route.Name == "sleepy-workflow" && route.Version == "1.0.0" {
						found = true
						break
					}
				}
				g.Expect(found).To(BeTrue(), "workflow route not present in gateway catalog: %#v", routes)
			}
			Eventually(verifyWorkflowRoute, 30*time.Second, time.Second).Should(Succeed())

			By("waiting for the runtime to observe the workflow definition")
			verifyRuntimeDefinition := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "logicflowruntime", "gateway-test-runtime",
					"-n", testNamespace,
					"-o", `jsonpath={.status.definitions[?(@.name=="sleepy-workflow")].name}`)
				out, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(out).To(Equal("sleepy-workflow"))
			}
			Eventually(verifyRuntimeDefinition, 2*time.Minute, 5*time.Second).Should(Succeed())

			By("waiting for the runtime Deployment rollout to complete")
			cmd := exec.Command("kubectl", "rollout", "status", "deployment/gateway-test-runtime",
				"-n", testNamespace, "--timeout=2m")
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())

			By("waiting for the runtime Service endpoints to be ready")
			verifyRuntimeEndpoints := func(g Gomega) {
				c := exec.Command("kubectl", "get", "endpoints", "gateway-test-runtime",
					"-n", testNamespace,
					"-o", "jsonpath={.subsets[*].addresses[*].ip}")
				output, err := utils.Run(c)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(output).NotTo(BeEmpty(), "Runtime Service has no ready endpoints")
			}
			Eventually(verifyRuntimeEndpoints, 2*time.Minute, 5*time.Second).Should(Succeed())

			// Applying the workflow rolls the Deployment; wait so the port-forward targets the new pod.
			By("waiting for the runtime Deployment rollout to finish")
			cmd = exec.Command("kubectl", "rollout", "status", "deployment/gateway-test-runtime",
				"-n", testNamespace, "--timeout=2m")
			_, err = utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())

			By("opening a port-forward to the runtime metrics endpoint")
			runnerURL, stopPortForward, err := startRunnerPortForwardInNamespace(testNamespace, "svc/gateway-test-runtime")
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(stopPortForward)

			By("waiting for the runner to register the workflow")
			verifyRunnerWorkflow := func(g Gomega) {
				resp, err := httpClient.Get(runnerURL + "/q/flow/definitions?namespace=" + url.QueryEscape(testNamespace))
				if err != nil {
					g.Expect(err).NotTo(HaveOccurred())
					return
				}
				defer func() { _ = resp.Body.Close() }()
				g.Expect(resp.StatusCode).To(Equal(http.StatusOK), "runner definitions endpoint should be ready")

				var definitions []struct {
					Namespace string `json:"namespace"`
					Name      string `json:"name"`
					Version   string `json:"version"`
				}
				g.Expect(json.NewDecoder(resp.Body).Decode(&definitions)).To(Succeed())
				found := false
				for _, definition := range definitions {
					if definition.Namespace == testNamespace && definition.Name == "sleepy-workflow" && definition.Version == "1.0.0" {
						found = true
						break
					}
				}
				g.Expect(found).To(BeTrue(), "workflow is not registered in the runner yet: %#v", definitions)
			}
			Eventually(verifyRunnerWorkflow, 2*time.Minute, time.Second).Should(Succeed())

			readCompletedCount := func() (float64, error) {
				resp, err := httpClient.Get(runnerURL + "/q/metrics")
				if err != nil {
					return 0, err
				}
				defer func() { _ = resp.Body.Close() }()
				if resp.StatusCode != http.StatusOK {
					return 0, fmt.Errorf("metrics endpoint returned %s", resp.Status)
				}
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					return 0, err
				}
				count, found, err := workflowCompletedMetric(string(body), "sleepy-workflow", "1.0.0")
				if err != nil {
					return 0, err
				}
				if !found {
					return 0, nil
				}
				return count, nil
			}
			var completedCountBefore float64
			Eventually(func(g Gomega) {
				count, err := readCompletedCount()
				g.Expect(err).NotTo(HaveOccurred())
				completedCountBefore = count
			}).WithTimeout(30 * time.Second).WithPolling(time.Second).Should(Succeed())

			By("posting async workflow execution through gateway ingress")
			execReq := map[string]interface{}{
				"workflowDefinitionId": "sleepy-workflow",
				"workflowVersion":      "1.0.0",
				"name":                 "TestUser",
			}
			execBody, err := json.Marshal(execReq)
			Expect(err).NotTo(HaveOccurred())

			execURL := fmt.Sprintf("%s/v1/runtime/%s/sleepy-workflow/1.0.0", gatewayURL, testNamespace)
			resp, err := httpClient.Post(execURL, "application/json", bytes.NewReader(execBody))
			Expect(err).NotTo(HaveOccurred(), "Failed to post workflow execution")
			defer func() { _ = resp.Body.Close() }()
			respBytes, err := io.ReadAll(resp.Body)
			Expect(err).NotTo(HaveOccurred())
			Expect(resp.StatusCode).To(Equal(http.StatusAccepted), "Execution should be accepted; response: %s", string(respBytes))

			var execResp map[string]interface{}
			err = json.Unmarshal(respBytes, &execResp)
			Expect(err).NotTo(HaveOccurred())
			instanceID, ok := execResp["instanceId"].(string)
			Expect(ok).To(BeTrue(), "Response should include instanceId")
			Expect(instanceID).NotTo(BeEmpty(), "instanceId should not be empty")

			By("suspending the workflow instance")
			suspendURL := fmt.Sprintf("%s/v1/runtime/%s/sleepy-workflow/instance/%s/suspend", gatewayURL, testNamespace, instanceID)
			suspendReq, err := http.NewRequest("POST", suspendURL, nil)
			Expect(err).NotTo(HaveOccurred())
			resp, err = httpClient.Do(suspendReq)
			Expect(err).NotTo(HaveOccurred(), "Failed to suspend instance")
			defer func() { _ = resp.Body.Close() }()
			Expect(resp.StatusCode).To(Equal(http.StatusOK), "Suspend should succeed")

			By("resuming the workflow instance")
			resumeURL := fmt.Sprintf("%s/v1/runtime/%s/sleepy-workflow/instance/%s/resume", gatewayURL, testNamespace, instanceID)
			resumeReq, err := http.NewRequest("POST", resumeURL, nil)
			Expect(err).NotTo(HaveOccurred())
			resp, err = httpClient.Do(resumeReq)
			Expect(err).NotTo(HaveOccurred(), "Failed to resume instance")
			defer func() { _ = resp.Body.Close() }()
			Expect(resp.StatusCode).To(Equal(http.StatusOK), "Resume should succeed")

			By("waiting for workflow to complete")
			verifyCompletion := func(g Gomega) {
				completedCount, err := readCompletedCount()
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(completedCount).To(BeNumerically(">", completedCountBefore),
					"workflow completion metric has not increased")
			}
			Eventually(verifyCompletion, 2*time.Minute, 10*time.Second).Should(Succeed())
		})

		It("should cancel a running workflow instance routed to the runner pod", func() {
			const gatewayURL = "http://" + gatewayHost
			httpClient := &http.Client{Timeout: 10 * time.Second}

			By("opening a port-forward to the runtime to observe active instances")
			runnerURL, stopPortForward, err := startRunnerPortForwardInNamespace(testNamespace, "svc/gateway-test-runtime")
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(stopPortForward)

			listActiveInstanceIDs := func() ([]string, error) {
				resp, err := httpClient.Get(runnerURL + "/q/flow/instances")
				if err != nil {
					return nil, err
				}
				defer func() { _ = resp.Body.Close() }()
				if resp.StatusCode != http.StatusOK {
					return nil, fmt.Errorf("runner instances endpoint returned %s", resp.Status)
				}
				var active struct {
					Instances []struct {
						InstanceID string `json:"instanceId"`
					} `json:"instances"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&active); err != nil {
					return nil, err
				}
				ids := make([]string, 0, len(active.Instances))
				for _, inst := range active.Instances {
					ids = append(ids, inst.InstanceID)
				}
				return ids, nil
			}

			By("starting a workflow instance through the gateway")
			execURL := fmt.Sprintf("%s/v1/runtime/%s/sleepy-workflow/1.0.0", gatewayURL, testNamespace)
			resp, err := httpClient.Post(execURL, "application/json",
				bytes.NewReader([]byte(`{"name": "CancelUser"}`)))
			Expect(err).NotTo(HaveOccurred(), "Failed to post workflow execution")
			respBytes, err := io.ReadAll(resp.Body)
			Expect(err).NotTo(HaveOccurred())
			_ = resp.Body.Close()
			Expect(resp.StatusCode).To(Equal(http.StatusAccepted), "Execution should be accepted; response: %s", string(respBytes))

			var execResp map[string]interface{}
			Expect(json.Unmarshal(respBytes, &execResp)).To(Succeed())
			instanceID, ok := execResp["instanceId"].(string)
			Expect(ok).To(BeTrue(), "Response should include instanceId: %s", string(respBytes))

			By("waiting for the instance to become active on the runner")
			Eventually(func(g Gomega) {
				ids, err := listActiveInstanceIDs()
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(ids).To(ContainElement(instanceID),
					"instance %s is not active on the runner yet: %v", instanceID, ids)
			}, 30*time.Second, time.Second).Should(Succeed())

			By("cancelling the instance through the gateway")
			cancelURL := fmt.Sprintf("%s/v1/runtime/%s/sleepy-workflow/instance/%s/cancel", gatewayURL, testNamespace, instanceID)
			cancelResp, err := httpClient.Post(cancelURL, "application/json", nil)
			Expect(err).NotTo(HaveOccurred(), "Failed to cancel instance")
			cancelBytes, err := io.ReadAll(cancelResp.Body)
			Expect(err).NotTo(HaveOccurred())
			_ = cancelResp.Body.Close()
			Expect(cancelResp.StatusCode).To(Equal(http.StatusOK),
				"Cancel should reach the runner pod; response: %s", string(cancelBytes))

			By("verifying the instance is no longer active on the runner")
			Eventually(func(g Gomega) {
				ids, err := listActiveInstanceIDs()
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(ids).NotTo(ContainElement(instanceID),
					"cancelled instance %s is still active on the runner: %v", instanceID, ids)
			}, 30*time.Second, time.Second).Should(Succeed())
		})

		It("should list the runtime and definition in the gateway topology", func() {
			client := &http.Client{Timeout: 10 * time.Second}
			topologyURL := "http://" + gatewayHost + "/v1/topology?namespace=" + url.QueryEscape(testNamespace)

			Eventually(func(g Gomega) {
				resp, err := client.Get(topologyURL)
				g.Expect(err).NotTo(HaveOccurred())
				defer func() { _ = resp.Body.Close() }()
				g.Expect(resp.StatusCode).To(Equal(http.StatusOK))

				var topology struct {
					Nodes []struct {
						Kind      string `json:"kind"`
						Namespace string `json:"namespace"`
						Name      string `json:"name"`
					} `json:"nodes"`
				}
				g.Expect(json.NewDecoder(resp.Body).Decode(&topology)).To(Succeed())

				var runtimes, definitions []string
				for _, node := range topology.Nodes {
					switch node.Kind {
					case "LogicFlowRuntime":
						runtimes = append(runtimes, node.Namespace+"/"+node.Name)
					case "LogicFlowDefinition":
						definitions = append(definitions, node.Namespace+"/"+node.Name)
					}
				}
				g.Expect(runtimes).To(ConsistOf(testNamespace + "/gateway-test-runtime"))
				g.Expect(definitions).To(ConsistOf(testNamespace + "/e2e-gateway-sleepy-v1-0-0"))
			}, 30*time.Second, time.Second).Should(Succeed())
		})
	})
}

func workflowCompletedMetric(metrics, workflow, workflowVersion string) (float64, bool, error) {
	for _, line := range strings.Split(metrics, "\n") {
		if !strings.HasPrefix(line, "quarkus_flow_workflow_completed_total{") ||
			!strings.Contains(line, `workflow="`+workflow+`"`) ||
			!strings.Contains(line, `workflowVersion="`+workflowVersion+`"`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false, fmt.Errorf("malformed workflow completion metric %q", line)
		}
		count, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		return count, true, err
	}
	return 0, false, nil
}
