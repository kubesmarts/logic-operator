package v1

import (
	"context"
	"fmt"
	"testing"
)

func TestLogicFlowRuntimeValidator_ValidateCreate(t *testing.T) {
	v := &LogicFlowRuntimeValidator{}
	ctx := context.Background()

	tests := []struct {
		name    string
		obj     *LogicFlowRuntime
		wantErr bool
	}{
		{
			name: "empty spec passes (defaults to NONE, no image)",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{},
			},
			wantErr: false,
		},
		{
			name: "API_KEY with apiKey spec passes",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					Security: RuntimeSecuritySpec{
						Type: RuntimeSecurityAPIKey,
						APIKey: &APIKeyAuthSpec{
							Keys: []APIKeySpec{{
								Name:      "test-key",
								SecretRef: SecretKeySelector{Name: "my-secret"},
								Roles:     []RuntimeSecurityRole{RuntimeSecurityRoleInvoker},
							}},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "API_KEY without apiKey spec rejected",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					Security: RuntimeSecuritySpec{
						Type: RuntimeSecurityAPIKey,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "OIDC with oidc spec passes",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					Security: RuntimeSecuritySpec{
						Type: RuntimeSecurityOIDC,
						OIDC: &OIDCAuthSpec{
							AuthServerURL: "https://keycloak.example.com/realms/flow",
							ClientID:      "flow-client",
							ClientSecret:  SecretKeySelector{Name: "oidc-secret"},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "OIDC without oidc spec rejected",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					Security: RuntimeSecuritySpec{
						Type: RuntimeSecurityOIDC,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "OIDC with empty authServerUrl rejected",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					Security: RuntimeSecuritySpec{
						Type: RuntimeSecurityOIDC,
						OIDC: &OIDCAuthSpec{
							AuthServerURL: "",
							ClientID:      "flow-client",
							ClientSecret:  SecretKeySelector{Name: "oidc-secret"},
						},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "minimal image with platform DB mode rejected",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					RuntimeSpec: RuntimeSpec{
						ApplicationSpec: ApplicationSpec{
							Image: fmt.Sprintf("%s/%s:0.15.1-%s", FlowRunnerRegistry, FlowRunnerImage, ImageVariantMinimal),
						},
					},
					PersistenceMode: &[]PersistenceMode{PersistenceModePlatformDB}[0],
				},
			},
			wantErr: true,
		},
		{
			name: "standard image with PlatformDB mode succeeds",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					RuntimeSpec: RuntimeSpec{
						ApplicationSpec: ApplicationSpec{
							Image: fmt.Sprintf("%s/%s:0.15.1-%s", FlowRunnerRegistry, FlowRunnerImage, ImageVariantStandard),
						},
					},
					PersistenceMode: &[]PersistenceMode{PersistenceModePlatformDB}[0],
				},
			},
			wantErr: false,
		},
		{
			name: "custom image with platform DB passes (no validation)",
			obj: &LogicFlowRuntime{
				Spec: LogicFlowRuntimeSpec{
					RuntimeSpec: RuntimeSpec{
						ApplicationSpec: ApplicationSpec{
							Image: "my-registry.io/custom-runner:latest",
						},
					},
					PersistenceMode: &[]PersistenceMode{PersistenceModePlatformDB}[0],
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.ValidateCreate(ctx, tt.obj)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCreate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLogicFlowRuntimeValidator_ValidateUpdate(t *testing.T) {
	v := &LogicFlowRuntimeValidator{}
	ctx := context.Background()

	t.Run("same validations run on update", func(t *testing.T) {
		oldObj := &LogicFlowRuntime{Spec: LogicFlowRuntimeSpec{}}
		newObj := &LogicFlowRuntime{
			Spec: LogicFlowRuntimeSpec{
				Security: RuntimeSecuritySpec{
					Type: RuntimeSecurityAPIKey,
				},
			},
		}
		_, err := v.ValidateUpdate(ctx, oldObj, newObj)
		if err == nil {
			t.Error("ValidateUpdate() expected error for API_KEY without keys")
		}
	})
}

func TestLogicFlowRuntimeValidator_ValidateDelete(t *testing.T) {
	v := &LogicFlowRuntimeValidator{}
	_, err := v.ValidateDelete(context.Background(), &LogicFlowRuntime{})
	if err != nil {
		t.Errorf("ValidateDelete() unexpected error: %v", err)
	}
}

func TestRuntime_AllowsOmittedPlatformRef(t *testing.T) {
	validator := &LogicFlowRuntimeValidator{}

	runtime := &LogicFlowRuntime{
		Spec: LogicFlowRuntimeSpec{
			// platformRef is omitted
			PlatformRef: nil,
		},
	}

	_, err := validator.ValidateCreate(context.Background(), runtime)
	if err != nil {
		t.Fatalf("Expected no error when platformRef is omitted, got: %v", err)
	}
}

func TestRuntime_RejectsPlatformRefWithEmptyName(t *testing.T) {
	validator := &LogicFlowRuntimeValidator{}

	runtime := &LogicFlowRuntime{
		Spec: LogicFlowRuntimeSpec{
			PlatformRef: &PlatformReference{
				Name: "",
			},
		},
	}

	_, err := validator.ValidateCreate(context.Background(), runtime)
	if err == nil {
		t.Fatal("Expected error when platformRef has empty Name, got nil")
	}
}

func TestRunnerImageVariant(t *testing.T) {
	const digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pinnedMinimal := "registry.example.com/olm/runner" + digest
	pinnedStandard := "registry.example.com/olm/runner-std" + digest

	t.Setenv(EnvRelatedImageFlowRunnerMinimal, pinnedMinimal)
	t.Setenv(EnvRelatedImageFlowRunnerStandard, pinnedStandard)

	tests := []struct {
		name        string
		image       string
		wantVariant string
		wantKnown   bool
	}{
		{"exact match minimal (digest-pinned)", pinnedMinimal, ImageVariantMinimal, true},
		{"exact match standard (digest-pinned)", pinnedStandard, ImageVariantStandard, true},
		{"tagged on quay.io minimal", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-minimal", ImageVariantMinimal, true},
		{"tagged on quay.io standard", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-standard", ImageVariantStandard, true},
		{"tagged on mirror host", "mirror.example.com:5000/mirrored/quarkus-flow-runner:1.4.0-standard", ImageVariantStandard, true},
		{"tag and digest, tag wins", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-minimal" + digest, ImageVariantMinimal, true},
		{"digest only, not env value", "quay.io/quarkiverse/quarkus-flow-runner" + digest, "", false},
		{"non-runner image", "my-registry.io/custom-runner:1.0-standard", "", false},
		{"registry port without tag", "mirror.example.com:5000/quarkus-flow-runner", "", false},
		{"tag without variant suffix", "quay.io/quarkiverse/quarkus-flow-runner:latest", "", false},
		{"empty image", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			variant, known := runnerImageVariant(tt.image)
			if variant != tt.wantVariant || known != tt.wantKnown {
				t.Errorf("runnerImageVariant(%q) = (%q, %v), want (%q, %v)", tt.image, variant, known, tt.wantVariant, tt.wantKnown)
			}
		})
	}
}

func TestLogicFlowRuntimeValidator_RunnerVariantResolution(t *testing.T) {
	const digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pinnedMinimal := "registry.example.com/olm/runner-min" + digest
	pinnedStandard := "registry.example.com/olm/runner-std" + digest
	t.Setenv(EnvRelatedImageFlowRunnerMinimal, pinnedMinimal)
	t.Setenv(EnvRelatedImageFlowRunnerStandard, pinnedStandard)

	v := &LogicFlowRuntimeValidator{}
	ctx := context.Background()
	newRT := func(image string, mode PersistenceMode) *LogicFlowRuntime {
		return &LogicFlowRuntime{Spec: LogicFlowRuntimeSpec{
			RuntimeSpec:     RuntimeSpec{ApplicationSpec: ApplicationSpec{Image: image}},
			PersistenceMode: &mode,
		}}
	}

	tests := []struct {
		name    string
		image   string
		mode    PersistenceMode
		wantErr bool
	}{
		{"exact minimal with PlatformDB rejected", pinnedMinimal, PersistenceModePlatformDB, true},
		{"exact minimal with Ephemeral accepted", pinnedMinimal, PersistenceModeEphemeral, false},
		{"exact standard with Ephemeral rejected", pinnedStandard, PersistenceModeEphemeral, true},
		{"exact standard with PlatformDB accepted", pinnedStandard, PersistenceModePlatformDB, false},
		{"parsed minimal on mirror with PlatformDB rejected", "mirror.example.com/quarkus-flow-runner:1.4.0-minimal", PersistenceModePlatformDB, true},
		{"parsed standard on mirror with Ephemeral rejected", "mirror.example.com/quarkus-flow-runner:1.4.0-standard", PersistenceModeEphemeral, true},
		{"parsed tag+digest minimal with PlatformDB rejected", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-minimal" + digest, PersistenceModePlatformDB, true},
		{"unknown variant digest-only accepted with PlatformDB", "quay.io/quarkiverse/quarkus-flow-runner" + digest, PersistenceModePlatformDB, false},
		{"unknown variant digest-only accepted with Ephemeral", "quay.io/quarkiverse/quarkus-flow-runner" + digest, PersistenceModeEphemeral, false},
		{"unknown tag accepted", "quay.io/quarkiverse/quarkus-flow-runner:latest", PersistenceModePlatformDB, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.ValidateCreate(ctx, newRT(tt.image, tt.mode))
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCreate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestApplyLogicFlowRuntimeDefaults_PersistenceModeFromVariant(t *testing.T) {
	const digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pinnedStandard := "registry.example.com/olm/runner-std" + digest
	t.Setenv(EnvRelatedImageFlowRunnerStandard, pinnedStandard)

	tests := []struct {
		name  string
		image string
		want  PersistenceMode
	}{
		{"no image", "", PersistenceModeEphemeral},
		{"exact standard", pinnedStandard, PersistenceModePlatformDB},
		{"parsed standard", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-standard", PersistenceModePlatformDB},
		{"parsed minimal", "quay.io/quarkiverse/quarkus-flow-runner:1.4.0-minimal", PersistenceModeEphemeral},
		{"unknown variant", "quay.io/quarkiverse/quarkus-flow-runner" + digest, PersistenceModeEphemeral},
		{"non-runner image", "my-registry.io/custom-runner:1.0-standard", PersistenceModeEphemeral},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := &LogicFlowRuntime{Spec: LogicFlowRuntimeSpec{
				RuntimeSpec: RuntimeSpec{ApplicationSpec: ApplicationSpec{Image: tt.image}},
			}}
			ApplyLogicFlowRuntimeDefaults(rt)
			if rt.Spec.PersistenceMode == nil || *rt.Spec.PersistenceMode != tt.want {
				t.Errorf("persistenceMode = %v, want %v", rt.Spec.PersistenceMode, tt.want)
			}
		})
	}
}
