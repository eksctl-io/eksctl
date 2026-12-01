package cmdutils

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/aws/aws-sdk-go-v2/aws"

	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
)

var _ = Describe("pod identity association workload identity flags", func() {
	const (
		templateARN = "arn:aws:iam::111122223333:workload-identity-template/t"
		providerARN = "arn:aws:iam::111122223333:workload-identity-provider/p"
	)

	type flagsEntry struct {
		isUpdate bool
		args     []string
		// expected is the config passed to setConfig; nil if setConfig must not be called.
		expected *api.PodIdentityWorkloadIdentityConfig
	}

	DescribeTable("builds the workload identity config from the flags", func(e flagsEntry) {
		cobraCmd := &cobra.Command{Use: "test", Run: func(*cobra.Command, []string) {}}
		var got *api.PodIdentityWorkloadIdentityConfig
		AddWorkloadIdentityFlags(&Cmd{CobraCommand: cobraCmd}, cobraCmd.Flags(), e.isUpdate, func(c *api.PodIdentityWorkloadIdentityConfig) {
			got = c
		})
		cobraCmd.SetArgs(e.args)
		Expect(cobraCmd.Execute()).To(Succeed())
		Expect(got).To(Equal(e.expected))
	},
		Entry("no flags", flagsEntry{}),
		Entry("create with the template and provider ARNs", flagsEntry{
			args: []string{"--workload-identity-template-arn", templateARN, "--workload-identity-provider-arn", providerARN},
			expected: &api.PodIdentityWorkloadIdentityConfig{
				Enabled:     aws.Bool(true),
				TemplateARN: aws.String(templateARN),
				ProviderARN: aws.String(providerARN),
			},
		}),
		Entry("update with --enable-workload-identity", flagsEntry{
			isUpdate: true,
			args:     []string{"--enable-workload-identity"},
			expected: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
		}),
		Entry("update with --enable-workload-identity=true", flagsEntry{
			isUpdate: true,
			args:     []string{"--enable-workload-identity=true"},
			expected: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
		}),
		Entry("update with --enable-workload-identity=false disables workload identity", flagsEntry{
			isUpdate: true,
			args:     []string{"--enable-workload-identity=false"},
			expected: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false)},
		}),
		Entry("update with --disable-workload-identity", flagsEntry{
			isUpdate: true,
			args:     []string{"--disable-workload-identity"},
			expected: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false)},
		}),
		Entry("update with --disable-workload-identity=false enables workload identity", flagsEntry{
			isUpdate: true,
			args:     []string{"--disable-workload-identity=false"},
			expected: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)},
		}),
		Entry("update with --enable-workload-identity and the ARNs", flagsEntry{
			isUpdate: true,
			args: []string{
				"--enable-workload-identity",
				"--workload-identity-template-arn", templateARN,
				"--workload-identity-provider-arn", providerARN,
			},
			expected: &api.PodIdentityWorkloadIdentityConfig{
				Enabled:     aws.Bool(true),
				TemplateARN: aws.String(templateARN),
				ProviderARN: aws.String(providerARN),
			},
		}),
		Entry("update with only the ARNs leaves enabled unset", flagsEntry{
			isUpdate: true,
			args:     []string{"--workload-identity-template-arn", templateARN, "--workload-identity-provider-arn", providerARN},
			expected: &api.PodIdentityWorkloadIdentityConfig{
				TemplateARN: aws.String(templateARN),
				ProviderARN: aws.String(providerARN),
			},
		}),
	)

	type validationEntry struct {
		pia         api.PodIdentityAssociation
		isCreate    bool
		expectedErr string
	}

	DescribeTable("validates the flags with the config file rules, naming flags in errors", func(e validationEntry) {
		err := validateWorkloadIdentityFlags(e.pia, e.isCreate)
		if e.expectedErr == "" {
			Expect(err).NotTo(HaveOccurred())
			return
		}
		Expect(err).To(MatchError(e.expectedErr))
	},
		Entry("no workload identity flags", validationEntry{}),
		Entry("create with both ARNs", validationEntry{
			isCreate: true,
			pia: api.PodIdentityAssociation{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
				Enabled:     aws.Bool(true),
				TemplateARN: aws.String(templateARN),
				ProviderARN: aws.String(providerARN),
			}},
		}),
		Entry("create with only the template ARN", validationEntry{
			isCreate: true,
			pia: api.PodIdentityAssociation{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
				Enabled:     aws.Bool(true),
				TemplateARN: aws.String(templateARN),
			}},
			expectedErr: "--workload-identity-template-arn and --workload-identity-provider-arn must be specified together",
		}),
		Entry("update with only the provider ARN", validationEntry{
			pia: api.PodIdentityAssociation{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
				ProviderARN: aws.String(providerARN),
			}},
			expectedErr: "--workload-identity-template-arn and --workload-identity-provider-arn must be specified together",
		}),
		Entry("update enabling workload identity without ARNs", validationEntry{
			pia: api.PodIdentityAssociation{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
				Enabled: aws.Bool(true),
			}},
		}),
		Entry("update clearing the ARNs while enabling workload identity", validationEntry{
			pia: api.PodIdentityAssociation{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
				Enabled:     aws.Bool(true),
				TemplateARN: aws.String(""),
				ProviderARN: aws.String(""),
			}},
			expectedErr: "--workload-identity-template-arn and --workload-identity-provider-arn cannot be cleared while workload identity is enabled",
		}),
		Entry("update disabling workload identity with a target role ARN", validationEntry{
			pia: api.PodIdentityAssociation{
				TargetRoleARN: aws.String("arn:aws:iam::444455556666:role/target"),
				WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
					Enabled: aws.Bool(false),
				},
			},
		}),
		Entry("update enabling workload identity with a target role ARN", validationEntry{
			pia: api.PodIdentityAssociation{
				TargetRoleARN: aws.String("arn:aws:iam::444455556666:role/target"),
				WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{
					Enabled: aws.Bool(true),
				},
			},
			expectedErr: "--target-role-arn cannot be specified when workload identity is enabled",
		}),
	)
})
