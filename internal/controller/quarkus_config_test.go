package controller

import (
	"testing"

	"github.com/onsi/gomega"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"k8s.io/utils/ptr"
)

func TestPersistenceEnvVars_NilReturnsNil(t *testing.T) {
	g := gomega.NewWithT(t)
	g.Expect(persistenceQuarkusEnvVars(nil)).To(gomega.BeNil())
	g.Expect(persistenceQuarkusEnvVars(&logicv1.DatastoreSpec{})).To(gomega.BeNil())
}

func TestQuartzPersistenceEnvVars_UsesNamedDatasourceAndIndependentConfiguration(t *testing.T) {
	g := gomega.NewWithT(t)
	p := &logicv1.DatastoreSpec{
		PostgreSQL: &logicv1.PersistencePostgreSQL{
			SecretRef: logicv1.PostgreSQLSecretOptions{
				Name:        "quartz-creds",
				UserKey:     "SCHEDULER_USER",
				PasswordKey: "SCHEDULER_PASSWORD",
			},
			ServiceRef: logicv1.PostgreSQLServiceOptions{
				Name:           "scheduler-postgres",
				Namespace:      "databases",
				DatabaseName:   "schedulers",
				DatabaseSchema: "quartz-state",
			},
		},
	}

	envs := quartzPersistenceQuarkusEnvVars(p)
	g.Expect(envs).To(gomega.HaveLen(3))
	g.Expect(*envs[0].Name).To(gomega.Equal("QUARKUS_DATASOURCE_FLOW_QUARTZ_USERNAME"))
	g.Expect(*envs[0].ValueFrom.SecretKeyRef.Name).To(gomega.Equal("quartz-creds"))
	g.Expect(*envs[0].ValueFrom.SecretKeyRef.Key).To(gomega.Equal("SCHEDULER_USER"))
	g.Expect(*envs[1].Name).To(gomega.Equal("QUARKUS_DATASOURCE_FLOW_QUARTZ_PASSWORD"))
	g.Expect(*envs[1].ValueFrom.SecretKeyRef.Key).To(gomega.Equal("SCHEDULER_PASSWORD"))
	g.Expect(*envs[2].Name).To(gomega.Equal("QUARKUS_DATASOURCE_FLOW_QUARTZ_JDBC_URL"))
	g.Expect(*envs[2].Value).To(gomega.Equal("jdbc:postgresql://scheduler-postgres.databases.svc.cluster.local:5432/schedulers?currentSchema=quartz-state"))
}

func TestQuartzPersistenceEnvVars_NilUsesEmbeddedDefaultDatasourceFallback(t *testing.T) {
	g := gomega.NewWithT(t)
	g.Expect(quartzPersistenceQuarkusEnvVars(nil)).To(gomega.BeNil())
	g.Expect(quartzPersistenceQuarkusEnvVars(&logicv1.DatastoreSpec{})).To(gomega.BeNil())
}

func TestWithQuartzMigrationEnvVars_DisablesMigrateAtStartWhenSchemaIsOwnedElsewhere(t *testing.T) {
	for _, strategy := range []logicv1.DBMigrationStrategyType{logicv1.DBMigrationStrategyJob, logicv1.DBMigrationStrategyNone} {
		g := gomega.NewWithT(t)
		c := corev1ac.Container().WithName(ContainerNameRunner)
		WithQuartzMigrationEnvVars(&logicv1.DatastoreSpec{DBMigrationStrategy: strategy})(c)
		g.Expect(c.Env).To(gomega.HaveLen(1), "strategy %s", strategy)
		g.Expect(*c.Env[0].Name).To(gomega.Equal("QUARKUS_FLYWAY_FLOW_QUARTZ_MIGRATE_AT_START"))
		g.Expect(*c.Env[0].Value).To(gomega.Equal("false"))
	}
}

func TestWithQuartzMigrationEnvVars_KeepsRunnerMigrationForService(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName(ContainerNameRunner)
	WithQuartzMigrationEnvVars(&logicv1.DatastoreSpec{DBMigrationStrategy: logicv1.DBMigrationStrategyService})(c)
	WithQuartzMigrationEnvVars(nil)(c)
	g.Expect(c.Env).To(gomega.BeEmpty())
}

func TestPersistenceEnvVars_CustomSecretKeys(t *testing.T) {
	g := gomega.NewWithT(t)
	p := &logicv1.DatastoreSpec{
		PostgreSQL: &logicv1.PersistencePostgreSQL{
			SecretRef: logicv1.PostgreSQLSecretOptions{
				Name:        testPGCreds,
				UserKey:     "DB_USER",
				PasswordKey: "DB_PASS",
			},
			ServiceRef: logicv1.PostgreSQLServiceOptions{
				Name: testPostgresName,
			},
		},
	}

	envs := persistenceQuarkusEnvVars(p)
	g.Expect(*envs[0].ValueFrom.SecretKeyRef.Key).To(gomega.Equal("DB_USER"))
	g.Expect(*envs[1].ValueFrom.SecretKeyRef.Key).To(gomega.Equal("DB_PASS"))
}

func TestPersistenceEnvVars_ServiceRefBuildsJdbcUrl(t *testing.T) {
	g := gomega.NewWithT(t)
	p := &logicv1.DatastoreSpec{
		PostgreSQL: &logicv1.PersistencePostgreSQL{
			SecretRef: logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
			ServiceRef: logicv1.PostgreSQLServiceOptions{
				Name:           testPostgresName,
				Namespace:      "databases",
				Port:           ptr.To(5433),
				DatabaseName:   "workflows",
				DatabaseSchema: "runtime-schema",
			},
		},
	}

	envs := persistenceQuarkusEnvVars(p)
	g.Expect(envs).To(gomega.HaveLen(4)) // username, password, jdbc url, schema
	g.Expect(*envs[2].Value).To(gomega.Equal("jdbc:postgresql://postgres.databases.svc.cluster.local:5433/workflows?currentSchema=runtime-schema"))
}

func TestPersistenceEnvVars_ExplicitNamespace(t *testing.T) {
	g := gomega.NewWithT(t)
	p := &logicv1.DatastoreSpec{
		PostgreSQL: &logicv1.PersistencePostgreSQL{
			SecretRef: logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
			ServiceRef: logicv1.PostgreSQLServiceOptions{
				Name:      testPostgresName,
				Namespace: "my-namespace",
			},
		},
	}

	envs := persistenceQuarkusEnvVars(p)
	g.Expect(*envs[2].Value).To(gomega.Equal("jdbc:postgresql://postgres.my-namespace.svc.cluster.local:5432/logicflow"))
}

func TestPersistenceEnvVars_TLSAppendsSslMode(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("with schema query param", func(t *testing.T) {
		g = gomega.NewWithT(t)
		p := &logicv1.DatastoreSpec{
			PostgreSQL: &logicv1.PersistencePostgreSQL{
				SecretRef: logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
				ServiceRef: logicv1.PostgreSQLServiceOptions{
					Name:           testPostgresName,
					DatabaseSchema: "myschema",
				},
				TLS: &logicv1.TLSConnection{Enabled: true, TLSMode: logicv1.TLSModeVerifyFull},
			},
		}
		envs := persistenceQuarkusEnvVars(p)
		// JDBC URL is always at index 2 (username, password, jdbc, then optional schema)
		g.Expect(*envs[2].Value).To(gomega.ContainSubstring("?currentSchema=myschema&sslmode=verify-full"))
	})

	t.Run("without query params uses question mark", func(t *testing.T) {
		g = gomega.NewWithT(t)
		p := &logicv1.DatastoreSpec{
			PostgreSQL: &logicv1.PersistencePostgreSQL{
				SecretRef: logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
				ServiceRef: logicv1.PostgreSQLServiceOptions{
					Name:         "postgres",
					Port:         ptr.To(5432),
					DatabaseName: "mydb",
				},
				TLS: &logicv1.TLSConnection{Enabled: true, TLSMode: logicv1.TLSModeRequire},
			},
		}
		envs := persistenceQuarkusEnvVars(p)
		g.Expect(*envs[2].Value).To(gomega.Equal("jdbc:postgresql://postgres:5432/mydb?sslmode=require"))
	})

	t.Run("defaults to prefer when mode empty", func(t *testing.T) {
		g = gomega.NewWithT(t)
		p := &logicv1.DatastoreSpec{
			PostgreSQL: &logicv1.PersistencePostgreSQL{
				SecretRef: logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
				ServiceRef: logicv1.PostgreSQLServiceOptions{
					Name:         "postgres",
					Port:         ptr.To(5432),
					DatabaseName: "mydb",
				},
				TLS: &logicv1.TLSConnection{Enabled: true},
			},
		}
		envs := persistenceQuarkusEnvVars(p)
		g.Expect(*envs[2].Value).To(gomega.Equal("jdbc:postgresql://postgres:5432/mydb?sslmode=prefer"))
	})
}

func TestSecurityEnvVars_None(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("default empty type", func(t *testing.T) {
		g = gomega.NewWithT(t)
		envs := securityEnvVars(logicv1.RuntimeSecuritySpec{})
		g.Expect(envs).To(gomega.HaveLen(1))
		g.Expect(*envs[0].Name).To(gomega.Equal("QUARKUS_FLOW_RUNNER_SECURITY_TYPE"))
		g.Expect(*envs[0].Value).To(gomega.Equal("none"))
	})

	t.Run("explicit NONE", func(t *testing.T) {
		g = gomega.NewWithT(t)
		envs := securityEnvVars(logicv1.RuntimeSecuritySpec{Type: logicv1.RuntimeSecurityNone})
		g.Expect(envs).To(gomega.HaveLen(1))
		g.Expect(*envs[0].Value).To(gomega.Equal("none"))
	})
}

func TestSecurityEnvVars_APIKey(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("single key with roles", func(t *testing.T) {
		g = gomega.NewWithT(t)
		sec := logicv1.RuntimeSecuritySpec{
			Type: logicv1.RuntimeSecurityAPIKey,
			APIKey: &logicv1.APIKeyAuthSpec{
				Keys: []logicv1.APIKeySpec{
					{
						Name:      "service-a",
						SecretRef: logicv1.SecretKeySelector{Name: "api-secret", Key: "token"},
						Roles:     []logicv1.RuntimeSecurityRole{logicv1.RuntimeSecurityRoleAdmin, logicv1.RuntimeSecurityRoleInvoker},
					},
				},
			},
		}

		envs := securityEnvVars(sec)
		g.Expect(envs).To(gomega.HaveLen(4))

		g.Expect(*envs[0].Value).To(gomega.Equal("api-key"))

		g.Expect(*envs[1].Name).To(gomega.Equal(`QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"service-a"__SECRET`))
		g.Expect(*envs[1].ValueFrom.SecretKeyRef.Name).To(gomega.Equal("api-secret"))
		g.Expect(*envs[1].ValueFrom.SecretKeyRef.Key).To(gomega.Equal("token"))

		g.Expect(*envs[2].Name).To(gomega.Equal(`QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"service-a"__ROLES`))
		g.Expect(*envs[2].Value).To(gomega.Equal("flow-admin,flow-invoker"))

		g.Expect(*envs[3].Name).To(gomega.Equal(`QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"service-a"__NAMESPACES`))
		g.Expect(*envs[3].Value).To(gomega.Equal("*"))
	})

	t.Run("multiple keys", func(t *testing.T) {
		g = gomega.NewWithT(t)
		sec := logicv1.RuntimeSecuritySpec{
			Type: logicv1.RuntimeSecurityAPIKey,
			APIKey: &logicv1.APIKeyAuthSpec{
				Keys: []logicv1.APIKeySpec{
					{Name: "a", SecretRef: logicv1.SecretKeySelector{Name: "s-a", Key: "v"}, Roles: []logicv1.RuntimeSecurityRole{logicv1.RuntimeSecurityRoleAdmin}},
					{Name: "b", SecretRef: logicv1.SecretKeySelector{Name: "s-b", Key: "v"}, Roles: []logicv1.RuntimeSecurityRole{logicv1.RuntimeSecurityRoleInvoker}},
				},
			},
		}
		envs := securityEnvVars(sec)
		g.Expect(envs).To(gomega.HaveLen(7)) // type + 2*(secret+roles+namespaces)
	})
}

func TestSecurityEnvVars_OIDC(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("all fields", func(t *testing.T) {
		g = gomega.NewWithT(t)
		sec := logicv1.RuntimeSecuritySpec{
			Type: logicv1.RuntimeSecurityOIDC,
			OIDC: &logicv1.OIDCAuthSpec{
				AuthServerURL: "https://keycloak.example.com/realms/flow",
				ClientID:      "flow-app",
				ClientSecret:  logicv1.SecretKeySelector{Name: "oidc-secret", Key: "client-secret"},
				RolesClaim:    "realm_access.roles",
			},
		}

		envs := securityEnvVars(sec)
		g.Expect(envs).To(gomega.HaveLen(5))
		g.Expect(*envs[0].Value).To(gomega.Equal("oidc"))
		g.Expect(*envs[1].Value).To(gomega.Equal("https://keycloak.example.com/realms/flow"))
		g.Expect(*envs[2].Value).To(gomega.Equal("flow-app"))
		g.Expect(*envs[3].ValueFrom.SecretKeyRef.Name).To(gomega.Equal("oidc-secret"))
		g.Expect(*envs[4].Name).To(gomega.Equal("QUARKUS_OIDC_ROLES_CLAIM"))
		g.Expect(*envs[4].Value).To(gomega.Equal("realm_access.roles"))
	})

	t.Run("default rolesClaim omitted", func(t *testing.T) {
		g = gomega.NewWithT(t)
		sec := logicv1.RuntimeSecuritySpec{
			Type: logicv1.RuntimeSecurityOIDC,
			OIDC: &logicv1.OIDCAuthSpec{
				AuthServerURL: "https://keycloak.example.com/realms/flow",
				ClientID:      "flow-app",
				ClientSecret:  logicv1.SecretKeySelector{Name: "oidc-secret", Key: "secret"},
				RolesClaim:    "roles",
			},
		}
		envs := securityEnvVars(sec)
		g.Expect(envs).To(gomega.HaveLen(4))
		for _, env := range envs {
			g.Expect(*env.Name).NotTo(gomega.Equal("QUARKUS_OIDC_ROLES_CLAIM"))
		}
	})
}

func TestDefaultRunnerImage_AutoSelect(t *testing.T) {
	g := gomega.NewWithT(t)
	minimalExpected := logicv1.ResolveFlowRunnerImage(logicv1.ImageVariantMinimal)
	standardExpected := logicv1.ResolveFlowRunnerImage(logicv1.ImageVariantStandard)

	t.Run("no persistence selects minimal", func(t *testing.T) {
		g = gomega.NewWithT(t)
		c := corev1ac.Container().WithName(ContainerNameRunner)
		DefaultRunnerImage(nil)(c)
		g.Expect(*c.Image).To(gomega.Equal(minimalExpected))
	})

	t.Run("with persistence selects standard", func(t *testing.T) {
		g = gomega.NewWithT(t)
		c := corev1ac.Container().WithName(ContainerNameRunner)
		persistence := &logicv1.DatastoreSpec{
			PostgreSQL: &logicv1.PersistencePostgreSQL{},
		}
		DefaultRunnerImage(persistence)(c)
		g.Expect(*c.Image).To(gomega.Equal(standardExpected))
	})
}

func TestDefaultRunnerImage_PreservesUserImage(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("explicit image not overwritten", func(t *testing.T) {
		g = gomega.NewWithT(t)
		c := corev1ac.Container().WithName(ContainerNameRunner).WithImage("my-registry/custom-runner:1.0")
		DefaultRunnerImage(nil)(c)
		g.Expect(*c.Image).To(gomega.Equal("my-registry/custom-runner:1.0"))
	})

	t.Run("explicit image not overwritten even with persistence", func(t *testing.T) {
		g = gomega.NewWithT(t)
		c := corev1ac.Container().WithName(ContainerNameRunner).WithImage("my-registry/custom-runner:1.0")
		persistence := &logicv1.DatastoreSpec{PostgreSQL: &logicv1.PersistencePostgreSQL{}}
		DefaultRunnerImage(persistence)(c)
		g.Expect(*c.Image).To(gomega.Equal("my-registry/custom-runner:1.0"))
	})
}

func TestDefaultProbes_SetsWhenNil(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	DefaultQuarkusProbes(probeTunings{})(c)

	g.Expect(c.LivenessProbe).NotTo(gomega.BeNil())
	g.Expect(*c.LivenessProbe.HTTPGet.Path).To(gomega.Equal("/q/health/live"))
	g.Expect(*c.LivenessProbe.InitialDelaySeconds).To(gomega.Equal(int32(30)))
	g.Expect(*c.LivenessProbe.PeriodSeconds).To(gomega.Equal(int32(10)))

	g.Expect(c.ReadinessProbe).NotTo(gomega.BeNil())
	g.Expect(*c.ReadinessProbe.HTTPGet.Path).To(gomega.Equal("/q/health/ready"))
	g.Expect(*c.ReadinessProbe.InitialDelaySeconds).To(gomega.Equal(int32(10)))
	g.Expect(*c.ReadinessProbe.PeriodSeconds).To(gomega.Equal(int32(5)))
}

func TestDefaultProbes_PreservesUserOverride(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithLivenessProbe(corev1ac.Probe().
			WithHTTPGet(corev1ac.HTTPGetAction().WithPath("/custom/live")).
			WithInitialDelaySeconds(60)).
		WithReadinessProbe(corev1ac.Probe().
			WithHTTPGet(corev1ac.HTTPGetAction().WithPath("/custom/ready")).
			WithInitialDelaySeconds(5))

	DefaultQuarkusProbes(probeTunings{})(c)

	g.Expect(*c.LivenessProbe.HTTPGet.Path).To(gomega.Equal("/custom/live"))
	g.Expect(*c.LivenessProbe.InitialDelaySeconds).To(gomega.Equal(int32(60)))
	g.Expect(*c.ReadinessProbe.HTTPGet.Path).To(gomega.Equal("/custom/ready"))
	g.Expect(*c.ReadinessProbe.InitialDelaySeconds).To(gomega.Equal(int32(5)))
}

func TestDefaultProbes_AppliesPlatformTimingsKeepingHandler(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")
	tunings := probeTunings{
		Liveness:  &logicv1.ProbeTuning{PeriodSeconds: ptr.To(int32(20)), FailureThreshold: ptr.To(int32(6))},
		Readiness: &logicv1.ProbeTuning{InitialDelaySeconds: ptr.To(int32(0)), TimeoutSeconds: ptr.To(int32(9))},
	}

	DefaultQuarkusProbes(tunings)(c)

	// tuned timings replace the defaults, the handler is kept
	g.Expect(*c.LivenessProbe.HTTPGet.Path).To(gomega.Equal("/q/health/live"))
	g.Expect(*c.LivenessProbe.PeriodSeconds).To(gomega.Equal(int32(20)))
	g.Expect(*c.LivenessProbe.FailureThreshold).To(gomega.Equal(int32(6)))
	// timings the platform did not set keep the operator default
	g.Expect(*c.LivenessProbe.InitialDelaySeconds).To(gomega.Equal(int32(30)))
	g.Expect(*c.LivenessProbe.TimeoutSeconds).To(gomega.Equal(int32(3)))

	g.Expect(*c.ReadinessProbe.HTTPGet.Path).To(gomega.Equal("/q/health/ready"))
	// an explicit zero is a value, not unset
	g.Expect(*c.ReadinessProbe.InitialDelaySeconds).To(gomega.Equal(int32(0)))
	g.Expect(*c.ReadinessProbe.TimeoutSeconds).To(gomega.Equal(int32(9)))
	g.Expect(*c.ReadinessProbe.PeriodSeconds).To(gomega.Equal(int32(5)))
	g.Expect(*c.ReadinessProbe.FailureThreshold).To(gomega.Equal(int32(3)))
}

func TestDefaultProbes_RuntimeProbeWinsWholeOverPlatformTimings(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithLivenessProbe(corev1ac.Probe().
			WithHTTPGet(corev1ac.HTTPGetAction().WithPath("/custom/live")).
			WithInitialDelaySeconds(60))
	tunings := probeTunings{
		Liveness:  &logicv1.ProbeTuning{InitialDelaySeconds: ptr.To(int32(1)), PeriodSeconds: ptr.To(int32(20))},
		Readiness: &logicv1.ProbeTuning{PeriodSeconds: ptr.To(int32(7))},
	}

	DefaultQuarkusProbes(tunings)(c)

	g.Expect(*c.LivenessProbe.HTTPGet.Path).To(gomega.Equal("/custom/live"))
	g.Expect(*c.LivenessProbe.InitialDelaySeconds).To(gomega.Equal(int32(60)))
	g.Expect(c.LivenessProbe.PeriodSeconds).To(gomega.BeNil())
	// the probe the runtime did not define is still tuned
	g.Expect(*c.ReadinessProbe.PeriodSeconds).To(gomega.Equal(int32(7)))
}

func TestDefaultProbes_EmptyTuningKeepsOperatorDefaults(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	DefaultQuarkusProbes(probeTunings{Liveness: &logicv1.ProbeTuning{}})(c)

	g.Expect(*c.LivenessProbe.InitialDelaySeconds).To(gomega.Equal(int32(30)))
	g.Expect(*c.LivenessProbe.PeriodSeconds).To(gomega.Equal(int32(10)))
	g.Expect(*c.ReadinessProbe.PeriodSeconds).To(gomega.Equal(int32(5)))
}

func TestDurableStartupProbe_DefaultsWithoutTunings(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	DurableStartupProbe(probeTunings{})(c)

	g.Expect(*c.StartupProbe.HTTPGet.Path).To(gomega.Equal("/q/health/ready"))
	g.Expect(*c.StartupProbe.InitialDelaySeconds).To(gomega.Equal(int32(0)))
	g.Expect(*c.StartupProbe.PeriodSeconds).To(gomega.Equal(int32(5)))
	g.Expect(*c.StartupProbe.TimeoutSeconds).To(gomega.Equal(int32(3)))
	g.Expect(*c.StartupProbe.FailureThreshold).To(gomega.Equal(int32(12)))
}

func TestDurableStartupProbe_AppliesPlatformTimingsKeepingHandler(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")
	tunings := probeTunings{
		Startup: &logicv1.ProbeTuning{PeriodSeconds: ptr.To(int32(10)), FailureThreshold: ptr.To(int32(30))},
	}

	DurableStartupProbe(tunings)(c)

	g.Expect(*c.StartupProbe.HTTPGet.Path).To(gomega.Equal("/q/health/ready"))
	g.Expect(*c.StartupProbe.PeriodSeconds).To(gomega.Equal(int32(10)))
	g.Expect(*c.StartupProbe.FailureThreshold).To(gomega.Equal(int32(30)))
	g.Expect(*c.StartupProbe.TimeoutSeconds).To(gomega.Equal(int32(3)))
}

func TestDurableStartupProbe_RuntimeProbeWinsWhole(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithStartupProbe(corev1ac.Probe().
			WithHTTPGet(corev1ac.HTTPGetAction().WithPath("/custom/started")).
			WithFailureThreshold(2))
	tunings := probeTunings{
		Startup: &logicv1.ProbeTuning{PeriodSeconds: ptr.To(int32(10)), FailureThreshold: ptr.To(int32(30))},
	}

	DurableStartupProbe(tunings)(c)

	g.Expect(*c.StartupProbe.HTTPGet.Path).To(gomega.Equal("/custom/started"))
	g.Expect(*c.StartupProbe.FailureThreshold).To(gomega.Equal(int32(2)))
	g.Expect(c.StartupProbe.PeriodSeconds).To(gomega.BeNil())
}

func TestPlatformProbeTimingsFlowFromMergeToContainer(t *testing.T) {
	g := gomega.NewWithT(t)
	sel := SelectorLabels("test")
	app := &logicv1.ApplicationSpec{Image: testImageBase}
	defaults := &logicv1.ApplicationDefaultsSpec{
		Container: logicv1.ContainerDefaultsSpec{
			LivenessProbe: &logicv1.ProbeTuning{PeriodSeconds: ptr.To(int32(20))},
		},
	}

	effective, tunings, err := mergeApplicationDefaults(app, defaults)
	g.Expect(err).NotTo(gomega.HaveOccurred())

	spec := ToDeploymentSpec(ContainerNameRunner, &effective, sel, sel, DefaultQuarkusProbes(tunings))

	probe := spec.Template.Spec.Containers[0].LivenessProbe
	g.Expect(*probe.HTTPGet.Path).To(gomega.Equal("/q/health/live"))
	g.Expect(*probe.PeriodSeconds).To(gomega.Equal(int32(20)))
}

func TestDeploymentAndServiceAreWiredTogether(t *testing.T) {
	g := gomega.NewWithT(t)

	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName
	rt.Namespace = "prod"
	rt.Labels = map[string]string{testLabelTeam: testPlatformLabel}

	childLabels := ChildLabels(rt)
	selLabels := SelectorLabels(rt.Name)

	deploySpec := ToDeploymentSpec(ContainerNameRunner, &rt.Spec.ApplicationSpec, childLabels, selLabels)
	svc := QuarkusService(rt, logicv1.LogicFlowRuntimeKind)

	// Service selector must be a subset of the Deployment's pod template labels
	for k, v := range svc.Spec.Selector {
		g.Expect(deploySpec.Template.Labels).To(gomega.HaveKeyWithValue(k, v),
			"service selector label %s=%s missing from deployment pod template labels", k, v)
	}

	// Deployment selector must match Service selector (both use SelectorLabels)
	g.Expect(deploySpec.Selector.MatchLabels).To(gomega.Equal(svc.Spec.Selector))

	// Both reference the same owner
	g.Expect(svc.OwnerReferences).To(gomega.HaveLen(1))
	g.Expect(*svc.OwnerReferences[0].Name).To(gomega.Equal(rt.Name))
	g.Expect(*svc.OwnerReferences[0].Kind).To(gomega.Equal(logicv1.LogicFlowRuntimeKind))

	// Service exposes port 80 targeting the Quarkus Flow runner HTTP port.
	g.Expect(svc.Spec.Ports).To(gomega.HaveLen(1))
	g.Expect(*svc.Spec.Ports[0].Port).To(gomega.Equal(int32(80)))
	g.Expect(svc.Spec.Ports[0].TargetPort.IntValue()).To(gomega.Equal(int(logicv1.QuarkusFlowRunnerHTTPPort)))
	g.Expect(*svc.Spec.Ports[0].Name).To(gomega.Equal("http"))
}

func TestWithFlowSourcePath_SetsEnvVar(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	WithFlowSourcePath()(c)

	g.Expect(c.Env).To(gomega.HaveLen(1))
	g.Expect(*c.Env[0].Name).To(gomega.Equal("QUARKUS_FLOW_RUNNER_SOURCE_PATH"))
	g.Expect(*c.Env[0].Value).To(gomega.Equal(WorkflowMountPath))
}

func TestWithFlowSourcePath_OverridesUserValue(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithEnv(corev1ac.EnvVar().WithName("QUARKUS_FLOW_RUNNER_SOURCE_PATH").WithValue("/custom/path"))

	WithFlowSourcePath()(c)

	var count int
	for _, e := range c.Env {
		if e.Name != nil && *e.Name == "QUARKUS_FLOW_RUNNER_SOURCE_PATH" {
			count++
			g.Expect(*e.Value).To(gomega.Equal(WorkflowMountPath))
		}
	}
	g.Expect(count).To(gomega.Equal(1), "expected exactly one QUARKUS_FLOW_RUNNER_SOURCE_PATH env var")
}

func TestWithFlowSourcePath_PreservesOtherEnvVars(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithEnv(
			corev1ac.EnvVar().WithName("OTHER_VAR").WithValue("keep"),
			corev1ac.EnvVar().WithName("QUARKUS_FLOW_RUNNER_SOURCE_PATH").WithValue("/bad"),
			corev1ac.EnvVar().WithName("ANOTHER_VAR").WithValue("also-keep"),
		)

	WithFlowSourcePath()(c)

	g.Expect(c.Env).To(gomega.HaveLen(3))
	g.Expect(*c.Env[0].Name).To(gomega.Equal("OTHER_VAR"))
	g.Expect(*c.Env[1].Name).To(gomega.Equal("ANOTHER_VAR"))
	g.Expect(*c.Env[2].Name).To(gomega.Equal("QUARKUS_FLOW_RUNNER_SOURCE_PATH"))
	g.Expect(*c.Env[2].Value).To(gomega.Equal(WorkflowMountPath))
}

func testConfigMaps() []corev1.ConfigMap {
	return []corev1.ConfigMap{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "lfd-order-flow"},
			Data:       map[string]string{"order-flow.json": "{}"},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "lfd-payment-processor"},
			Data:       map[string]string{"payment-processor.json": "{}"},
		},
	}
}

func TestWithFlowVolumeMounts_AddsMountPerConfigMap(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")
	cms := testConfigMaps()

	WithFlowVolumeMounts(cms)(c)

	g.Expect(c.VolumeMounts).To(gomega.HaveLen(2))
	// First ConfigMap: lfd-order-flow → mounted as directory
	g.Expect(*c.VolumeMounts[0].Name).To(gomega.Equal("lfd-order-flow"))
	g.Expect(*c.VolumeMounts[0].MountPath).To(gomega.Equal(WorkflowMountPath + "/lfd-order-flow"))
	g.Expect(c.VolumeMounts[0].SubPath).To(gomega.BeNil())
	g.Expect(*c.VolumeMounts[0].ReadOnly).To(gomega.BeTrue())
	// Second ConfigMap: lfd-payment-processor → mounted as directory
	g.Expect(*c.VolumeMounts[1].Name).To(gomega.Equal("lfd-payment-processor"))
	g.Expect(*c.VolumeMounts[1].MountPath).To(gomega.Equal(WorkflowMountPath + "/lfd-payment-processor"))
	g.Expect(c.VolumeMounts[1].SubPath).To(gomega.BeNil())
	g.Expect(*c.VolumeMounts[1].ReadOnly).To(gomega.BeTrue())
}

func TestWithFlowVolumeMounts_EmptyConfigMapsNoMounts(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	WithFlowVolumeMounts(nil)(c)

	g.Expect(c.VolumeMounts).To(gomega.BeEmpty())
}

func TestFlowVolumes_ReturnsOneVolumePerConfigMap(t *testing.T) {
	g := gomega.NewWithT(t)
	cms := testConfigMaps()

	vols := FlowVolumes(cms)

	g.Expect(vols).To(gomega.HaveLen(2))
	g.Expect(*vols[0].Name).To(gomega.Equal("lfd-order-flow"))
	g.Expect(*vols[0].ConfigMap.Name).To(gomega.Equal("lfd-order-flow"))
	g.Expect(*vols[1].Name).To(gomega.Equal("lfd-payment-processor"))
	g.Expect(*vols[1].ConfigMap.Name).To(gomega.Equal("lfd-payment-processor"))
}

func TestFlowVolumes_EmptyConfigMapsReturnsEmpty(t *testing.T) {
	g := gomega.NewWithT(t)

	vols := FlowVolumes(nil)

	g.Expect(vols).To(gomega.BeEmpty())
}

func TestEffectiveReplicas_Default(t *testing.T) {
	g := gomega.NewWithT(t)
	app := &logicv1.ApplicationSpec{}
	g.Expect(effectiveReplicas(app)).To(gomega.Equal(int32(1)))
}

func TestEffectiveReplicas_ExplicitReplicas(t *testing.T) {
	g := gomega.NewWithT(t)
	app := &logicv1.ApplicationSpec{Replicas: int32Ptr(3)}
	g.Expect(effectiveReplicas(app)).To(gomega.Equal(int32(3)))
}

func TestEffectiveReplicas_PodTemplateOverrides(t *testing.T) {
	g := gomega.NewWithT(t)
	app := &logicv1.ApplicationSpec{
		Replicas:    int32Ptr(3),
		PodTemplate: logicv1.PodTemplateSpec{Replicas: int32Ptr(5)},
	}
	g.Expect(effectiveReplicas(app)).To(gomega.Equal(int32(5)))
}

func TestWithDurableEnvVars_SetsAllEnvVars(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName
	c := corev1ac.Container().WithName("test")

	WithDurableEnvVars(rt)(c)

	g.Expect(c.Env).To(gomega.HaveLen(7))
	g.Expect(*c.Env[0].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_LEADER_ENABLED"))
	g.Expect(*c.Env[0].Value).To(gomega.Equal("false"))
	g.Expect(*c.Env[1].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME"))
	g.Expect(*c.Env[1].Value).To(gomega.Equal(testRuntimeName))
	g.Expect(*c.Env[4].Name).To(gomega.Equal("POD_NAME"))
	g.Expect(*c.Env[4].ValueFrom.FieldRef.FieldPath).To(gomega.Equal("metadata.name"))
	g.Expect(*c.Env[5].Name).To(gomega.Equal("POD_NAMESPACE"))
	g.Expect(*c.Env[5].ValueFrom.FieldRef.FieldPath).To(gomega.Equal("metadata.namespace"))
	g.Expect(*c.Env[6].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_MEMBER_ACQUIRE_TIMEOUT"))
	g.Expect(*c.Env[6].Value).To(gomega.Equal(LeaseAcquireTimeoutDuration))
}

func TestWithDurableEnvVars_FiltersUserDuplicates(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName
	c := corev1ac.Container().WithName("test").
		WithEnv(
			corev1ac.EnvVar().WithName("OTHER_VAR").WithValue("keep"),
			corev1ac.EnvVar().WithName("QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME").WithValue("user-pool"),
			corev1ac.EnvVar().WithName("POD_NAME").WithValue("user-pod"),
		)

	WithDurableEnvVars(rt)(c)

	g.Expect(c.Env).To(gomega.HaveLen(8))
	g.Expect(*c.Env[0].Name).To(gomega.Equal("OTHER_VAR"))
	g.Expect(*c.Env[0].Value).To(gomega.Equal("keep"))
	g.Expect(*c.Env[1].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_LEADER_ENABLED"))
	g.Expect(*c.Env[2].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME"))
	g.Expect(*c.Env[2].Value).To(gomega.Equal(testRuntimeName))
	g.Expect(*c.Env[5].Name).To(gomega.Equal("POD_NAME"))
	g.Expect(*c.Env[6].Name).To(gomega.Equal("POD_NAMESPACE"))
	g.Expect(*c.Env[7].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_MEMBER_ACQUIRE_TIMEOUT"))
	g.Expect(*c.Env[7].Value).To(gomega.Equal("30S"))
}

func TestWithDurableEnvVars_AllowsUserLeaseTimeout(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName
	c := corev1ac.Container().WithName("test").
		WithEnv(
			corev1ac.EnvVar().WithName("QUARKUS_FLOW_DURABLE_KUBE_LEASE_MEMBER_ACQUIRE_TIMEOUT").WithValue("PT90S"),
		)

	WithDurableEnvVars(rt)(c)

	g.Expect(c.Env).To(gomega.HaveLen(7))
	// User-provided lease timeout should be preserved
	g.Expect(*c.Env[0].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_MEMBER_ACQUIRE_TIMEOUT"))
	g.Expect(*c.Env[0].Value).To(gomega.Equal("PT90S"))
	// Immutable vars should be set
	g.Expect(*c.Env[1].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_LEASE_LEADER_ENABLED"))
	g.Expect(*c.Env[2].Name).To(gomega.Equal("QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME"))
	g.Expect(*c.Env[5].Name).To(gomega.Equal("POD_NAME"))
	g.Expect(*c.Env[6].Name).To(gomega.Equal("POD_NAMESPACE"))
}
func envCount(c *corev1ac.ContainerApplyConfiguration, name string) (count int, value string) {
	for _, e := range c.Env {
		if e.Name != nil && *e.Name == name {
			count++
			if e.Value != nil {
				value = *e.Value
			}
		}
	}
	return count, value
}

func TestSetEnv_ReplacesExistingVarWithoutDuplicates(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithEnv(
			corev1ac.EnvVar().WithName("A").WithValue("user"),
			corev1ac.EnvVar().WithName("B").WithValue("keep"),
		)

	setEnv(c, envLiteral("A", "operator"), envLiteral("C", "new"))

	g.Expect(c.Env).To(gomega.HaveLen(3))
	count, value := envCount(c, "A")
	g.Expect(count).To(gomega.Equal(1))
	g.Expect(value).To(gomega.Equal("operator"))
	_, value = envCount(c, "B")
	g.Expect(value).To(gomega.Equal("keep"))
}

func TestSetEnvIfAbsent_KeepsExistingVar(t *testing.T) {
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test").
		WithEnv(corev1ac.EnvVar().WithName("A").WithValue("user"))

	setEnvIfAbsent(c, envLiteral("A", "default"), envLiteral("B", "default"))

	g.Expect(c.Env).To(gomega.HaveLen(2))
	_, value := envCount(c, "A")
	g.Expect(value).To(gomega.Equal("user"))
	_, value = envCount(c, "B")
	g.Expect(value).To(gomega.Equal("default"))
}

// Every operator-set variable must replace a same-named runtime or platform variable.
func TestOperatorOptions_NeverDuplicateExistingEnv(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName
	pg := &logicv1.DatastoreSpec{
		PostgreSQL: &logicv1.PersistencePostgreSQL{
			SecretRef:  logicv1.PostgreSQLSecretOptions{Name: "creds"},
			ServiceRef: logicv1.PostgreSQLServiceOptions{Name: "pg", Namespace: "db", DatabaseName: "flow", DatabaseSchema: "public"},
		},
	}
	enabled := true
	opts := []ContainerOption{
		WithQuarkusPersistenceEnvVars(pg),
		WithQuarkusQuartzPersistenceEnvVars(pg),
		WithSecurityEnvVars(logicv1.RuntimeSecuritySpec{}),
		WithStructuredLoggingEnvVars(&logicv1.StructuredLoggingSpec{Enabled: &enabled}),
		WithFlowSourcePath(),
		WithDurableEnvVars(rt),
		WithQuartzSchedulerEnvVars(rt),
	}

	// First pass collects the names the operator sets.
	probe := corev1ac.Container().WithName("test")
	for _, opt := range opts {
		opt(probe)
	}
	g.Expect(probe.Env).NotTo(gomega.BeEmpty())

	// Second pass: the same names already exist with a user value.
	c := corev1ac.Container().WithName("test")
	for _, e := range probe.Env {
		c.WithEnv(corev1ac.EnvVar().WithName(*e.Name).WithValue("user"))
	}
	for _, opt := range opts {
		opt(c)
	}

	g.Expect(c.Env).To(gomega.HaveLen(len(probe.Env)))
	for _, e := range probe.Env {
		count, _ := envCount(c, *e.Name)
		g.Expect(count).To(gomega.Equal(1), "env var %s duplicated", *e.Name)
	}
}

func TestNewMemberLease_Fields(t *testing.T) {
	g := gomega.NewWithT(t)
	dep := &appsv1.Deployment{}
	dep.Name = testRuntimeName
	dep.UID = "dep-uid-123"

	lease := newMemberLease("flow-pool-member-my-runtime-00", "default", testRuntimeName, dep)

	g.Expect(lease.Name).To(gomega.Equal("flow-pool-member-my-runtime-00"))
	g.Expect(lease.Namespace).To(gomega.Equal("default"))
	g.Expect(lease.Labels).To(gomega.HaveKeyWithValue("app.kubernetes.io/managed-by", DurableManagedByValue))
	g.Expect(lease.Labels).To(gomega.HaveKeyWithValue("app.kubernetes.io/component", DurableComponentValue))
	g.Expect(lease.Labels).To(gomega.HaveKeyWithValue(LabelDurablePool, testRuntimeName))
	g.Expect(lease.Labels).To(gomega.HaveKeyWithValue(LabelDurableIsLeader, "false"))
	g.Expect(*lease.Spec.LeaseDurationSeconds).To(gomega.Equal(LeaseDuration))
	g.Expect(lease.Spec.HolderIdentity).To(gomega.BeNil())
	g.Expect(lease.OwnerReferences).To(gomega.HaveLen(1))
	g.Expect(lease.OwnerReferences[0].Kind).To(gomega.Equal("Deployment"))
	g.Expect(lease.OwnerReferences[0].Name).To(gomega.Equal(testRuntimeName))
	g.Expect(*lease.OwnerReferences[0].Controller).To(gomega.BeFalse())
}

func TestMemberLeaseLabels(t *testing.T) {
	g := gomega.NewWithT(t)
	labels := memberLeaseLabels("my-pool")
	g.Expect(labels).To(gomega.HaveLen(4))
	g.Expect(labels[LabelDurablePool]).To(gomega.Equal("my-pool"))
	g.Expect(labels[LabelDurableIsLeader]).To(gomega.Equal("false"))
}

func TestDurableDeploymentStrategy_SingleReplica(t *testing.T) {
	g := gomega.NewWithT(t)
	s := durableDeploymentStrategy(1)
	g.Expect(*s.Type).To(gomega.Equal(appsv1.RecreateDeploymentStrategyType))
	g.Expect(s.RollingUpdate).To(gomega.BeNil())
}

func TestDurableDeploymentStrategy_ZeroReplica(t *testing.T) {
	g := gomega.NewWithT(t)
	s := durableDeploymentStrategy(0)
	g.Expect(*s.Type).To(gomega.Equal(appsv1.RecreateDeploymentStrategyType))
}

func TestDurableDeploymentStrategy_MultiReplica(t *testing.T) {
	g := gomega.NewWithT(t)
	s := durableDeploymentStrategy(3)
	g.Expect(*s.Type).To(gomega.Equal(appsv1.RollingUpdateDeploymentStrategyType))
	g.Expect(s.RollingUpdate).NotTo(gomega.BeNil())
	g.Expect(s.RollingUpdate.MaxUnavailable.IntValue()).To(gomega.Equal(1))
	g.Expect(s.RollingUpdate.MaxSurge.IntValue()).To(gomega.Equal(1))
}

func TestWithMetricsEnvVars_NotInjectedAfterUpgrade(t *testing.T) {
	// Regression: QUARKUS_FLOW_METRICS_ENABLED must not appear in any env var
	// emitted by the full non-persistent option set used in applyDeployment.
	// In quarkus-flow 1.0.0+ metrics auto-enable when Micrometer is present.
	g := gomega.NewWithT(t)
	c := corev1ac.Container().WithName("test")

	// Mirror the exact option set applyDeployment uses for a non-persistent runtime
	// (Persistence == nil, so WithDurableEnvVars is not appended).
	DefaultRunnerImage(nil)(c)
	WithQuarkusPersistenceEnvVars(nil)(c)
	WithSecurityEnvVars(logicv1.RuntimeSecuritySpec{})(c)
	DefaultQuarkusProbes(probeTunings{})(c)
	WithFlowSourcePath()(c)
	WithFlowVolumeMounts(nil)(c)

	for _, e := range c.Env {
		g.Expect(*e.Name).NotTo(gomega.Equal("QUARKUS_FLOW_METRICS_ENABLED"),
			"QUARKUS_FLOW_METRICS_ENABLED must not be injected in quarkus-flow 1.0.0+")
	}
}

func TestStructuredLoggingEnvVars_Nil(t *testing.T) {
	g := gomega.NewWithT(t)
	envs := structuredLoggingEnvVars(nil)
	g.Expect(envs).To(gomega.BeNil())
}

func TestStructuredLoggingEnvVars_IncludeWorkflowPayloads(t *testing.T) {
	g := gomega.NewWithT(t)
	logging := &logicv1.StructuredLoggingSpec{
		IncludeWorkflowPayloads: ptr.To(true),
	}
	envs := structuredLoggingEnvVars(logging)
	g.Expect(envs).To(gomega.HaveLen(1))
	g.Expect(*envs[0].Name).To(gomega.Equal("QUARKUS_FLOW_STRUCTURED_LOGGING_INCLUDE_WORKFLOW_PAYLOADS"))
	g.Expect(*envs[0].Value).To(gomega.Equal("true"))
}

func TestStructuredLoggingEnvVars_AllSettings(t *testing.T) {
	g := gomega.NewWithT(t)
	logging := &logicv1.StructuredLoggingSpec{
		Enabled:                 ptr.To(true),
		IncludeWorkflowPayloads: ptr.To(true),
		IncludeTaskPayloads:     ptr.To(false),
	}
	envs := structuredLoggingEnvVars(logging)
	g.Expect(envs).To(gomega.HaveLen(3))

	envMap := make(map[string]string)
	for _, e := range envs {
		envMap[*e.Name] = *e.Value
	}
	g.Expect(envMap["QUARKUS_FLOW_STRUCTURED_LOGGING_ENABLED"]).To(gomega.Equal("true"))
	g.Expect(envMap["QUARKUS_FLOW_STRUCTURED_LOGGING_INCLUDE_WORKFLOW_PAYLOADS"]).To(gomega.Equal("true"))
	g.Expect(envMap["QUARKUS_FLOW_STRUCTURED_LOGGING_INCLUDE_TASK_PAYLOADS"]).To(gomega.Equal("false"))
}

func TestSchedName_IsNamespaceSlashName(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "my-ns",
			Name:      "my-runtime",
		},
	}
	result := schedName(rt)
	g.Expect(result).To(gomega.Equal("my-ns/my-runtime"))
}

func TestQuartzEnv_ClusteredWhenReplicasGreaterThanOne(t *testing.T) {
	g := gomega.NewWithT(t)

	t.Run("replicas=2 returns clustered=true", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: "ns",
				Name:      "rt",
			},
			Spec: logicv1.LogicFlowRuntimeSpec{
				RuntimeSpec: logicv1.RuntimeSpec{
					ApplicationSpec: logicv1.ApplicationSpec{
						Replicas: ptr.To(int32(2)),
					},
				},
			},
		}
		c := corev1ac.Container().WithName(ContainerNameRunner)
		WithQuartzSchedulerEnvVars(rt)(c)

		envMap := make(map[string]string)
		for _, e := range c.Env {
			if e.Name != nil {
				envMap[*e.Name] = ""
				if e.Value != nil {
					envMap[*e.Name] = *e.Value
				}
			}
		}
		g.Expect(envMap["QUARKUS_QUARTZ_CLUSTERED"]).To(gomega.Equal("true"))
	})

	t.Run("replicas=1 returns clustered=false", func(t *testing.T) {
		g = gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: "ns",
				Name:      "rt",
			},
			Spec: logicv1.LogicFlowRuntimeSpec{
				RuntimeSpec: logicv1.RuntimeSpec{
					ApplicationSpec: logicv1.ApplicationSpec{
						Replicas: ptr.To(int32(1)),
					},
				},
			},
		}
		c := corev1ac.Container().WithName(ContainerNameRunner)
		WithQuartzSchedulerEnvVars(rt)(c)

		envMap := make(map[string]string)
		for _, e := range c.Env {
			if e.Name != nil {
				envMap[*e.Name] = ""
				if e.Value != nil {
					envMap[*e.Name] = *e.Value
				}
			}
		}
		g.Expect(envMap["QUARKUS_QUARTZ_CLUSTERED"]).To(gomega.Equal("false"))
	})
}

func TestQuartzEnv_InstanceIdIsAuto(t *testing.T) {
	g := gomega.NewWithT(t)
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "ns",
			Name:      "rt",
		},
		Spec: logicv1.LogicFlowRuntimeSpec{
			RuntimeSpec: logicv1.RuntimeSpec{
				ApplicationSpec: logicv1.ApplicationSpec{
					Replicas: ptr.To(int32(1)),
				},
			},
		},
	}
	c := corev1ac.Container().WithName(ContainerNameRunner)
	WithQuartzSchedulerEnvVars(rt)(c)

	envMap := make(map[string]string)
	for _, e := range c.Env {
		if e.Name != nil {
			envMap[*e.Name] = ""
			if e.Value != nil {
				envMap[*e.Name] = *e.Value
			}
		}
	}
	g.Expect(envMap["QUARKUS_QUARTZ_INSTANCE_ID"]).To(gomega.Equal("AUTO"))
}

func TestQuartzEnv_OmittedWhenEphemeral(t *testing.T) {
	g := gomega.NewWithT(t)

	// Build a deployment as applyDeployment does, with eff == nil (ephemeral).
	// WithQuartzSchedulerEnvVars is NOT included in opts, so quartz env vars should not be present.
	c := corev1ac.Container().WithName(ContainerNameRunner)
	opts := []ContainerOption{
		DefaultRunnerImage(nil),
		WithQuarkusPersistenceEnvVars(nil),
		DefaultQuarkusProbes(probeTunings{}),
		WithFlowSourcePath(),
	}
	for _, opt := range opts {
		opt(c)
	}

	// Assert that NONE of the Quartz env vars are present
	for _, e := range c.Env {
		if e.Name != nil {
			g.Expect(*e.Name).NotTo(gomega.Equal("QUARKUS_QUARTZ_INSTANCE_NAME"))
			g.Expect(*e.Name).NotTo(gomega.Equal("QUARKUS_QUARTZ_CLUSTERED"))
			g.Expect(*e.Name).NotTo(gomega.Equal("QUARKUS_QUARTZ_INSTANCE_ID"))
		}
	}
}

func TestPersistenceEnvVars_SchemaManagementStrategy(t *testing.T) {
	const schemaEnv = "QUARKUS_HIBERNATE_ORM_SCHEMA_MANAGEMENT_STRATEGY"
	base := func(strategy logicv1.DBMigrationStrategyType) *logicv1.DatastoreSpec {
		return &logicv1.DatastoreSpec{
			PostgreSQL: &logicv1.PersistencePostgreSQL{
				SecretRef:  logicv1.PostgreSQLSecretOptions{Name: testPGCreds},
				ServiceRef: logicv1.PostgreSQLServiceOptions{Name: "postgres"},
			},
			DBMigrationStrategy: strategy,
		}
	}
	findAC := func(envs []*corev1ac.EnvVarApplyConfiguration) *corev1ac.EnvVarApplyConfiguration {
		for _, e := range envs {
			if *e.Name == schemaEnv {
				return e
			}
		}
		return nil
	}

	for _, strategy := range []logicv1.DBMigrationStrategyType{logicv1.DBMigrationStrategyJob, logicv1.DBMigrationStrategyNone} {
		t.Run(string(strategy)+" disables Hibernate schema management", func(t *testing.T) {
			g := gomega.NewWithT(t)
			env := findAC(persistenceQuarkusEnvVars(base(strategy)))
			g.Expect(env).NotTo(gomega.BeNil())
			g.Expect(*env.Value).To(gomega.Equal("none"))
		})
	}

	for _, strategy := range []logicv1.DBMigrationStrategyType{logicv1.DBMigrationStrategyService, ""} {
		t.Run("strategy "+string(strategy)+" omits the env var", func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(findAC(persistenceQuarkusEnvVars(base(strategy)))).To(gomega.BeNil())
		})
	}

	t.Run("quartz datasource never sets it", func(t *testing.T) {
		g := gomega.NewWithT(t)
		g.Expect(findAC(quartzPersistenceQuarkusEnvVars(base(logicv1.DBMigrationStrategyJob)))).To(gomega.BeNil())
	})
}

func TestWithFlywayPersistenceVars(t *testing.T) {
	envOf := func(p *logicv1.DatastoreSpec) map[string]string {
		c := corev1ac.Container()
		WithFlywayPersistenceVars(p)(c)
		out := map[string]string{}
		for _, e := range c.Env {
			out[*e.Name] = *e.Value
		}
		return out
	}

	for _, strategy := range []logicv1.DBMigrationStrategyType{logicv1.DBMigrationStrategyJob, logicv1.DBMigrationStrategyNone} {
		t.Run(string(strategy)+" disables migrate at start", func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(envOf(&logicv1.DatastoreSpec{DBMigrationStrategy: strategy})).
				To(gomega.Equal(map[string]string{"QUARKUS_FLYWAY_MIGRATE_AT_START": "false"}))
		})
	}

	t.Run("service migrates at start", func(t *testing.T) {
		g := gomega.NewWithT(t)
		envs := envOf(&logicv1.DatastoreSpec{DBMigrationStrategy: logicv1.DBMigrationStrategyService})
		g.Expect(envs).To(gomega.HaveKeyWithValue("QUARKUS_FLYWAY_MIGRATE_AT_START", "true"))
		g.Expect(envs).To(gomega.HaveKeyWithValue("QUARKUS_FLYWAY_BASELINE_ON_MIGRATE", "true"))
		g.Expect(envOf(nil)).To(gomega.HaveKeyWithValue("QUARKUS_FLYWAY_MIGRATE_AT_START", "true"))
	})
}

func TestDefaultRunnerImage_UsesRelatedImageEnv(t *testing.T) {
	const minimalPinned = "registry.example.com/runner@" + testDigestA
	const standardPinned = "registry.example.com/runner@" + testDigestB
	t.Setenv(logicv1.EnvRelatedImageFlowRunnerMinimal, minimalPinned)
	t.Setenv(logicv1.EnvRelatedImageFlowRunnerStandard, standardPinned)

	t.Run("no persistence resolves the minimal variable", func(t *testing.T) {
		c := corev1ac.Container().WithName(ContainerNameRunner)
		DefaultRunnerImage(nil)(c)
		gomega.NewWithT(t).Expect(*c.Image).To(gomega.Equal(minimalPinned))
	})

	t.Run("persistence resolves the standard variable", func(t *testing.T) {
		c := corev1ac.Container().WithName(ContainerNameRunner)
		DefaultRunnerImage(&logicv1.DatastoreSpec{PostgreSQL: &logicv1.PersistencePostgreSQL{}})(c)
		gomega.NewWithT(t).Expect(*c.Image).To(gomega.Equal(standardPinned))
	})

	t.Run("a user image still wins over the variable", func(t *testing.T) {
		c := corev1ac.Container().WithName(ContainerNameRunner).WithImage("my-registry/custom-runner:1.0")
		DefaultRunnerImage(nil)(c)
		gomega.NewWithT(t).Expect(*c.Image).To(gomega.Equal("my-registry/custom-runner:1.0"))
	})
}
