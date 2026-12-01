package podidentityassociation_test

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	awseks "github.com/aws/aws-sdk-go-v2/service/eks"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/weaveworks/eksctl/pkg/actions/podidentityassociation"
	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
	"github.com/weaveworks/eksctl/pkg/testutils/mockprovider"
)

var _ = Describe("CheckAgentVersionForWorkloadIdentity", func() {
	type entry struct {
		autoMode        bool
		addonVersion    string
		addonErr        error
		expectedWarning string
		expectedErr     string
	}

	DescribeTable("checks the eks-pod-identity-agent addon version", func(e entry) {
		provider := mockprovider.NewMockProvider()
		provider.MockEKS().On("DescribeCluster", mock.Anything, mock.Anything).Return(&awseks.DescribeClusterOutput{
			Cluster: &ekstypes.Cluster{ComputeConfig: &ekstypes.ComputeConfigResponse{Enabled: aws.Bool(e.autoMode)}},
		}, nil)
		if !e.autoMode {
			var out *awseks.DescribeAddonOutput
			if e.addonErr == nil {
				out = &awseks.DescribeAddonOutput{Addon: &ekstypes.Addon{AddonVersion: aws.String(e.addonVersion)}}
			}
			provider.MockEKS().On("DescribeAddon", mock.Anything, &awseks.DescribeAddonInput{
				AddonName:   aws.String(api.PodIdentityAgentAddon),
				ClusterName: aws.String(clusterName),
			}).Return(out, e.addonErr)
		}

		warning, err := podidentityassociation.CheckAgentVersionForWorkloadIdentity(context.Background(), provider.MockEKS(), clusterName)
		if e.expectedErr != "" {
			Expect(err).To(MatchError(ContainSubstring(e.expectedErr)))
			return
		}
		Expect(err).NotTo(HaveOccurred())
		if e.expectedWarning == "" {
			Expect(warning).To(BeEmpty())
		} else {
			Expect(warning).To(ContainSubstring(e.expectedWarning))
		}
		provider.MockEKS().AssertExpectations(GinkgoT())
	},
		Entry("skips Auto Mode clusters", entry{autoMode: true}),
		Entry("accepts the minimum version", entry{addonVersion: "v1.5.0-eksbuild.3"}),
		Entry("accepts a higher build of the minimum version", entry{addonVersion: "v1.5.0-eksbuild.10"}),
		Entry("accepts a newer version", entry{addonVersion: "v1.6.2-eksbuild.1"}),
		Entry("warns for an earlier build of the minimum version", entry{
			addonVersion:    "v1.5.0-eksbuild.2",
			expectedWarning: `version v1.5.0-eksbuild.2 does not support IAM Workload Identity; update it to version v1.5.0-eksbuild.3 or later`,
		}),
		Entry("warns for an older version", entry{
			addonVersion:    "v1.4.1-eksbuild.3",
			expectedWarning: `version v1.4.1-eksbuild.3 does not support IAM Workload Identity; update it to version v1.5.0-eksbuild.3 or later`,
		}),
		Entry("warns when the addon is not installed", entry{
			addonErr:        &ekstypes.ResourceNotFoundException{},
			expectedWarning: `the "eks-pod-identity-agent" addon is not installed`,
		}),
		Entry("returns other DescribeAddon errors", entry{
			addonErr:    errors.New("throttled"),
			expectedErr: "throttled",
		}),
		Entry("returns an error for an unparseable version", entry{
			addonVersion: "latest",
			expectedErr:  `parsing "eks-pod-identity-agent" addon version "latest"`,
		}),
	)

	It("detects associations with workload identity enabled", func() {
		Expect(podidentityassociation.HasWorkloadIdentityEnabled([]api.PodIdentityAssociation{
			{},
			{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(false)}},
		})).To(BeFalse())
		Expect(podidentityassociation.HasWorkloadIdentityEnabled([]api.PodIdentityAssociation{
			{WorkloadIdentityConfig: &api.PodIdentityWorkloadIdentityConfig{Enabled: aws.Bool(true)}},
		})).To(BeTrue())
	})
})
