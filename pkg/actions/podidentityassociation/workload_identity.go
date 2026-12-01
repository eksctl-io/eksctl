package podidentityassociation

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awseks "github.com/aws/aws-sdk-go-v2/service/eks"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/blang/semver/v4"
	"github.com/kris-nova/logger"

	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
	"github.com/weaveworks/eksctl/pkg/awsapi"
)

// MinWorkloadIdentityAgentVersion is the minimum eks-pod-identity-agent addon version that supports IAM Workload Identity.
const MinWorkloadIdentityAgentVersion = "v1.5.0-eksbuild.3"

// HasWorkloadIdentityEnabled returns true if any of the pod identity associations enables workload identity.
func HasWorkloadIdentityEnabled(podIdentityAssociations []api.PodIdentityAssociation) bool {
	for _, pia := range podIdentityAssociations {
		if pia.WorkloadIdentityConfig.IsEnabled() {
			return true
		}
	}
	return false
}

// WarnIfAgentDoesNotSupportWorkloadIdentity logs a warning if any of the pod identity associations enables workload identity
// and the cluster's eks-pod-identity-agent addon does not support it. It never fails the command.
func WarnIfAgentDoesNotSupportWorkloadIdentity(ctx context.Context, eksAPI awsapi.EKS, clusterName string, podIdentityAssociations []api.PodIdentityAssociation) {
	if !HasWorkloadIdentityEnabled(podIdentityAssociations) {
		return
	}
	warning, err := CheckAgentVersionForWorkloadIdentity(ctx, eksAPI, clusterName)
	if err != nil {
		logger.Warning("skipping %q addon version check for IAM Workload Identity: %v", api.PodIdentityAgentAddon, err)
		return
	}
	if warning != "" {
		logger.Warning(warning)
	}
}

// CheckAgentVersionForWorkloadIdentity returns a warning if the eks-pod-identity-agent addon installed on the cluster
// is missing or older than MinWorkloadIdentityAgentVersion. Auto Mode clusters are skipped because the agent is part of the node AMI.
// An empty warning means the agent supports workload identity.
func CheckAgentVersionForWorkloadIdentity(ctx context.Context, eksAPI awsapi.EKS, clusterName string) (string, error) {
	autoMode, err := IsAutoModeEnabled(ctx, eksAPI, clusterName)
	if err != nil {
		return "", err
	}
	if autoMode {
		return "", nil
	}

	output, err := eksAPI.DescribeAddon(ctx, &awseks.DescribeAddonInput{
		AddonName:   aws.String(api.PodIdentityAgentAddon),
		ClusterName: aws.String(clusterName),
	})
	if err != nil {
		var notFoundErr *ekstypes.ResourceNotFoundException
		if errors.As(err, &notFoundErr) {
			return fmt.Sprintf("the %q addon is not installed; IAM Workload Identity requires version %s or later", api.PodIdentityAgentAddon, MinWorkloadIdentityAgentVersion), nil
		}
		return "", fmt.Errorf("calling %q: %w", fmt.Sprintf("EKS::DescribeAddon::%s", api.PodIdentityAgentAddon), err)
	}

	installed := aws.ToString(output.Addon.AddonVersion)
	supported, err := isMinAddonVersion(MinWorkloadIdentityAgentVersion, installed)
	if err != nil {
		return "", err
	}
	if !supported {
		return fmt.Sprintf("the %q addon version %s does not support IAM Workload Identity; update it to version %s or later using `eksctl update addon --cluster=%s --name=%s`",
			api.PodIdentityAgentAddon, installed, MinWorkloadIdentityAgentVersion, clusterName, api.PodIdentityAgentAddon), nil
	}
	return "", nil
}

// isMinAddonVersion reports whether addonVersion is at least minVersion, where both are addon versions such as
// v1.5.0-eksbuild.3. The core versions are compared first; when they are equal, the eksbuild numbers decide, so
// v1.5.0-eksbuild.2 is lower than v1.5.0-eksbuild.3 and v1.5.0-eksbuild.10 is higher. The -eksbuild suffix parses
// as a semver pre-release whose numeric part compares numerically, which gives exactly this ordering.
func isMinAddonVersion(minVersion, addonVersion string) (bool, error) {
	minV, err := semver.ParseTolerant(minVersion)
	if err != nil {
		return false, fmt.Errorf("parsing minimum version %q: %w", minVersion, err)
	}
	v, err := semver.ParseTolerant(addonVersion)
	if err != nil {
		return false, fmt.Errorf("parsing %q addon version %q: %w", api.PodIdentityAgentAddon, addonVersion, err)
	}
	return v.GE(minV), nil
}
