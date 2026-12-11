package e2e

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kubesmarts/logic-operator/api/version"
	controller "github.com/kubesmarts/logic-operator/internal/controller"
	"github.com/kubesmarts/logic-operator/test/utils"
)

const dbMigrationPlatformName = "dbmigration-e2e"
const dbMigrationNamespace = "logic-dbmigration"
const dbMigrationRuntimeName = "dbmigration-runtime"
const dbMigrationDataIndexName = dbMigrationPlatformName + "-data-index"

// dbMigrationBadSecretYAML - DDL credential with a wrong password, so the migration Job fails.
const dbMigrationBadSecretYAML = `
apiVersion: v1
kind: Secret
metadata:
  name: postgresql-bad-ddl-secret
  namespace: logic-dbmigration
type: Opaque
stringData:
  POSTGRESQL_USER: flowuser
  POSTGRESQL_PASSWORD: wrong-password
`

// dbMigrationPlatformYAML - runtime and Quartz migrate with the bad DDL credential; Quartz inherits
// the runtime connection. The runtime itself connects with the DML-only flowapp user.
const dbMigrationPlatformYAML = `
apiVersion: logic.kubesmarts.org/v1
kind: ClusterLogicPlatform
metadata:
  name: dbmigration-e2e
spec:
  targetNamespace: logic-dbmigration
  dataIndex:
    persistence:
      dbMigrationStrategy: job
      postgresql:
        secretRef:
          name: postgresql-secret
        serviceRef:
          name: postgresql
          namespace: logic-dbmigration
          databaseName: logicflow
          databaseSchema: data_index
  runtime:
    persistence:
      runtime:
        dbMigrationStrategy: job
        migrationSecretRef:
          name: postgresql-bad-ddl-secret
        postgresql:
          secretRef:
            name: postgresql-app-secret
          serviceRef:
            name: postgresql
            namespace: logic-dbmigration
            databaseName: logicflow
            databaseSchema: runtime
      quartz:
        dbMigrationStrategy: job
`

const dbMigrationRuntimeYAML = `
apiVersion: logic.kubesmarts.org/v1
kind: LogicFlowRuntime
metadata:
  name: dbmigration-runtime
  namespace: logic-dbmigration
spec:
  replicas: 1
  platformRef:
    name: dbmigration-e2e
  persistenceMode: PlatformDB
`

func dbMigrationTests() {
	Context("ClusterLogicPlatform schema migration Jobs", Ordered, func() {
		BeforeAll(func() {
			By("creating the migration namespace and PostgreSQL")
			cmd := exec.Command("kubectl", "create", "namespace", dbMigrationNamespace)
			_, _ = utils.Run(cmd) // ignore error if namespace already exists
			cmd = exec.Command("kubectl", "apply",
				"-f", "config/samples/persistence/postgresql.yaml", "-n", dbMigrationNamespace)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())

			By("waiting for PostgreSQL to be ready")
			waitForPG := func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "pod",
					"-l", "app=postgresql",
					"-n", dbMigrationNamespace,
					"-o", "jsonpath={.items[0].status.conditions[?(@.type=='Ready')].status}")
				out, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(out).To(Equal("True"))
			}
			Eventually(waitForPG, 3*time.Minute, 5*time.Second).Should(Succeed())

			By("applying the platform and runtime with a bad DDL credential")
			cmd = exec.Command("kubectl", "apply", "-f", "-")
			cmd.Stdin = strings.NewReader(dbMigrationBadSecretYAML + "---" + dbMigrationPlatformYAML + "---" + dbMigrationRuntimeYAML)
			_, err = utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())
		})

		AfterAll(func() {
			cmd := exec.Command("kubectl", "delete", "logicflowruntime", dbMigrationRuntimeName,
				"-n", dbMigrationNamespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)
			cmd = exec.Command("kubectl", "delete", "clusterlogicplatform", dbMigrationPlatformName, "--ignore-not-found")
			_, _ = utils.Run(cmd)
			Eventually(func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "clusterlogicplatform", dbMigrationPlatformName)
				_, err := utils.Run(cmd)
				g.Expect(err).To(HaveOccurred())
			}).WithTimeout(2 * time.Minute).Should(Succeed())
			cmd = exec.Command("kubectl", "delete", "namespace", dbMigrationNamespace, "--ignore-not-found")
			_, _ = utils.Run(cmd)
		})

		AfterEach(func() {
			if !CurrentSpecReport().Failed() {
				return
			}
			By("collecting migration Jobs, platform status and migrator logs on test failure")
			cmd := exec.Command("kubectl", "get", "jobs,pods", "-n", dbMigrationNamespace, "-o", "wide")
			if out, err := utils.Run(cmd); err == nil {
				_, _ = fmt.Fprintf(GinkgoWriter, "Jobs and pods:\n%s\n", out)
			}
			cmd = exec.Command("kubectl", "get", "clusterlogicplatform", dbMigrationPlatformName,
				"-o", "jsonpath={.status}")
			if out, err := utils.Run(cmd); err == nil {
				_, _ = fmt.Fprintf(GinkgoWriter, "Platform status:\n%s\n", out)
			}
			cmd = exec.Command("kubectl", "logs", "-n", dbMigrationNamespace,
				"-l", controller.LabelMigrationDatastore, "--all-containers", "--prefix", "--tail=100")
			if out, err := utils.Run(cmd); err == nil {
				_, _ = fmt.Fprintf(GinkgoWriter, "Migrator logs:\n%s\n", out)
			}
		})

		It("should hold the runtime Deployment while its migration Job fails", func() {
			By("waiting for the runtime migration to fail")
			Eventually(func(g Gomega) {
				g.Expect(migrationPhase(controller.MigrationStreamRuntime)).To(Equal("Failed"))
			}, 6*time.Minute, 5*time.Second).Should(Succeed())

			By("verifying the runtime reports the failed migration")
			Eventually(func(g Gomega) {
				cmd := exec.Command("kubectl", "get", "logicflowruntime", dbMigrationRuntimeName,
					"-n", dbMigrationNamespace,
					"-o", "jsonpath={.status.conditions[?(@.type=='DBMigration')].reason}")
				out, err := utils.Run(cmd)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(out).To(Equal("MigrationJobFailed"))
			}, time.Minute, 5*time.Second).Should(Succeed())

			By("verifying no runtime Deployment was created")
			cmd := exec.Command("kubectl", "get", "deployment", dbMigrationRuntimeName, "-n", dbMigrationNamespace)
			_, err := utils.Run(cmd)
			Expect(err).To(HaveOccurred(), "runtime Deployment must not exist while migration fails")
		})

		It("should migrate every datastore and roll out once the credential is fixed", func() {
			By("pointing the runtime migration at the valid DDL credential")
			cmd := exec.Command("kubectl", "patch", "clusterlogicplatform", dbMigrationPlatformName,
				"--type=merge", "-p",
				`{"spec":{"runtime":{"persistence":{"runtime":{"migrationSecretRef":{"name":"postgresql-secret"}}}}}}`)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())

			By("waiting for all migrations to succeed")
			Eventually(func(g Gomega) {
				for _, ds := range []string{
					controller.MigrationStreamRuntime,
					controller.MigrationStreamQuartz,
					controller.MigrationStreamDataIndex,
				} {
					g.Expect(migrationPhase(ds)).To(Equal("Succeeded"), "datastore %s", ds)
				}
			}, 5*time.Minute, 5*time.Second).Should(Succeed())

			By("verifying the migration Jobs created the schema as the DDL user")
			// Quartz inherits the runtime connection, so its tables land in the runtime schema.
			for _, t := range []struct{ schema, table string }{
				{"runtime", "%"},
				{"runtime", "qrtz\\_%"},
				{"data_index", "%"},
			} {
				Expect(tablesOwnedBy(t.schema, t.table, "flowuser")).To(BeNumerically(">", 0), "schema %s, tables %s", t.schema, t.table)
			}

			By("waiting for the runtime and Data Index Deployments to become available")
			for _, name := range []string{dbMigrationRuntimeName, dbMigrationDataIndexName} {
				Eventually(func(g Gomega) {
					cmd := exec.Command("kubectl", "get", "deployment", name, "-n", dbMigrationNamespace,
						"-o", "jsonpath={.status.availableReplicas}")
					out, err := utils.Run(cmd)
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(out).To(Equal("1"))
				}, 5*time.Minute, 5*time.Second).Should(Succeed(), "deployment %s", name)
			}

			By("verifying the runtime reports the completed migration")
			cmd = exec.Command("kubectl", "get", "logicflowruntime", dbMigrationRuntimeName,
				"-n", dbMigrationNamespace,
				"-o", "jsonpath={.status.conditions[?(@.type=='DBMigration')].status}")
			out, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(out).To(Equal("True"))
		})

		It("should label the migration Jobs and record their image in status", func() {
			const operatorVersionLabel = "logic.kubesmarts.org/operator-version"
			for _, ds := range []string{
				controller.MigrationStreamRuntime,
				controller.MigrationStreamQuartz,
				controller.MigrationStreamDataIndex,
			} {
				var job string
				Eventually(func(g Gomega) {
					job = migrationJobRef(ds)
					g.Expect(job).NotTo(BeEmpty(), "datastore %s", ds)
				}, 2*time.Minute, 5*time.Second).Should(Succeed())

				podLabels := map[string]string{
					"app.kubernetes.io/component":  "db-migrator",
					"app.kubernetes.io/part-of":    dbMigrationPlatformName,
					"app.kubernetes.io/version":    version.GetDBMigratorVersion(),
					"app.kubernetes.io/managed-by": "logic-operator",
				}
				objectLabels := map[string]string{operatorVersionLabel: version.GetOperatorVersion()}
				for k, v := range podLabels {
					objectLabels[k] = v
				}
				Eventually(func(g Gomega) {
					expectLabels(g, ".metadata.labels", objectLabels, nil, "job", job, "-n", dbMigrationNamespace)
					expectLabels(g, ".spec.template.metadata.labels", podLabels, []string{operatorVersionLabel}, "job", job, "-n", dbMigrationNamespace)
				}).Should(Succeed(), "datastore %s", ds)

				Eventually(func(g Gomega) {
					deployed, err := kubectlJSONPath("{.spec.template.spec.containers[0].image}", "job", job, "-n", dbMigrationNamespace)
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(migrationStatusField(ds, "image")).To(Equal(deployed), "datastore %s", ds)
				}).Should(Succeed())
			}
		})

		// Migrations run online: a new Job does not stop workloads already running on the old schema.
		It("should rerun migrations without restarting running Deployments", func() {
			By("recording the current Jobs and running pods")
			jobsBefore := map[string]string{}
			for _, ds := range []string{
				controller.MigrationStreamRuntime,
				controller.MigrationStreamQuartz,
				controller.MigrationStreamDataIndex,
			} {
				jobsBefore[ds] = migrationJobRef(ds)
			}
			podsBefore := runningPods()
			Expect(podsBefore).NotTo(BeEmpty())

			By("changing the migrator resources, which renames every migration Job")
			cmd := exec.Command("kubectl", "patch", "clusterlogicplatform", dbMigrationPlatformName,
				"--type=merge", "-p",
				`{"spec":{"dbMigrator":{"application":{"resources":{"limits":{"memory":"300Mi"}}}}}}`)
			_, err := utils.Run(cmd)
			Expect(err).NotTo(HaveOccurred())

			By("waiting for the new Jobs to succeed")
			Eventually(func(g Gomega) {
				for ds, before := range jobsBefore {
					g.Expect(migrationJobRef(ds)).NotTo(Equal(before), "datastore %s", ds)
					g.Expect(migrationPhase(ds)).To(Equal("Succeeded"), "datastore %s", ds)
				}
			}, 5*time.Minute, 5*time.Second).Should(Succeed())

			By("verifying the same pods kept running")
			Expect(runningPods()).To(Equal(podsBefore))
		})
	})
}

func migrationPhase(datastore string) string {
	return migrationStatusField(datastore, "phase")
}

func migrationJobRef(datastore string) string {
	return migrationStatusField(datastore, "jobRef")
}

func migrationStatusField(datastore, field string) string {
	cmd := exec.Command("kubectl", "get", "clusterlogicplatform", dbMigrationPlatformName,
		"-o", fmt.Sprintf("jsonpath={.status.dbMigrator.migrations[?(@.datastore=='%s')].%s}", datastore, field))
	out, err := utils.Run(cmd)
	Expect(err).NotTo(HaveOccurred())
	return strings.TrimSpace(out)
}

// runningPods returns the sorted names of the runtime and Data Index pods.
func runningPods() string {
	cmd := exec.Command("kubectl", "get", "pods", "-n", dbMigrationNamespace,
		"-l", fmt.Sprintf("app.kubernetes.io/name in (%s,%s)", dbMigrationRuntimeName, dbMigrationDataIndexName),
		"--field-selector=status.phase=Running",
		"--sort-by=.metadata.name",
		"-o", "jsonpath={.items[*].metadata.name}")
	out, err := utils.Run(cmd)
	Expect(err).NotTo(HaveOccurred())
	return strings.TrimSpace(out)
}

func tablesOwnedBy(schema, tablePattern, owner string) int {
	cmd := exec.Command("kubectl", "exec", "-n", dbMigrationNamespace, "deployment/postgresql", "--",
		"psql", "-U", "flowuser", "-d", "logicflow", "-tAc",
		fmt.Sprintf("SELECT count(*) FROM pg_tables WHERE schemaname = '%s' AND tablename LIKE '%s' AND tableowner = '%s'",
			schema, tablePattern, owner))
	out, err := utils.Run(cmd)
	Expect(err).NotTo(HaveOccurred())
	var n int
	_, err = fmt.Sscanf(strings.TrimSpace(out), "%d", &n)
	Expect(err).NotTo(HaveOccurred(), "psql output: %s", out)
	return n
}
