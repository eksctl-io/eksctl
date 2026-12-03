package v1alpha5_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
)

func TestValidatePodIdentityWorkloadIdentityConfig(t *testing.T) {
	const (
		templateARN = "arn:aws:iam::111122223333:workload-identity-template/my-template"
		providerARN = "arn:aws:iam::111122223333:workload-identity-provider/my-provider"
	)
	tests := []struct {
		name     string
		config   *api.PodIdentityWorkloadIdentityConfig
		target   *string
		isCreate bool
		wantErr  string
	}{
		{
			name:     "no config",
			isCreate: true,
		},
		{
			name:     "create enabled with both ARNs",
			config:   &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true), TemplateARN: aws.String(templateARN), ProviderARN: aws.String(providerARN)},
			isCreate: true,
		},
		{
			name:     "create without enabled",
			config:   &api.PodIdentityWorkloadIdentityConfig{TemplateARN: aws.String(templateARN), ProviderARN: aws.String(providerARN)},
			isCreate: true,
			wantErr:  "p.workloadIdentityConfig.enabled must be set",
		},
		{
			name:     "create enabled without ARNs",
			config:   &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
			isCreate: true,
			wantErr:  "p.workloadIdentityConfig.templateARN and p.workloadIdentityConfig.providerARN must be set when p.workloadIdentityConfig.enabled is true",
		},
		{
			name:     "create disabled without ARNs",
			config:   &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false)},
			isCreate: true,
		},
		{
			name:    "only one ARN",
			config:  &api.PodIdentityWorkloadIdentityConfig{TemplateARN: aws.String(templateARN)},
			wantErr: "p.workloadIdentityConfig.templateARN and p.workloadIdentityConfig.providerARN must be specified together",
		},
		{
			name:   "update enabled without ARNs keeps stored ARNs",
			config: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
		},
		{
			name:   "update ARNs only",
			config: &api.PodIdentityWorkloadIdentityConfig{TemplateARN: aws.String(templateARN), ProviderARN: aws.String(providerARN)},
		},
		{
			name:   "update clears ARNs while disabling",
			config: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false), TemplateARN: aws.String(""), ProviderARN: aws.String("")},
		},
		{
			name:    "update clears ARNs while enabling",
			config:  &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true), TemplateARN: aws.String(""), ProviderARN: aws.String("")},
			wantErr: "p.workloadIdentityConfig.templateARN and p.workloadIdentityConfig.providerARN cannot be cleared while p.workloadIdentityConfig.enabled is true",
		},
		{
			name:     "enabled with targetRoleARN",
			config:   &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true), TemplateARN: aws.String(templateARN), ProviderARN: aws.String(providerARN)},
			target:   aws.String("arn:aws:iam::444455556666:role/target"),
			isCreate: true,
			wantErr:  "targetRoleARN cannot be specified when p.workloadIdentityConfig.enabled is true",
		},
		{
			name:   "enabled while clearing targetRoleARN",
			config: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
			target: aws.String(""),
		},
		{
			name:   "disabled with targetRoleARN",
			config: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false)},
			target: aws.String("arn:aws:iam::444455556666:role/target"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pia := api.PodIdentityAssociation{
				Namespace:              "default",
				ServiceAccountName:     "default",
				TargetRoleARN:          tt.target,
				WorkloadIdentityConfig: tt.config,
			}
			err := api.ValidatePodIdentityWorkloadIdentityConfig(pia, "p", tt.isCreate)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || err.Error() != tt.wantErr):
				t.Fatalf("expected error %q, got %v", tt.wantErr, err)
			}
		})
	}
}
