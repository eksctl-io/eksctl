package cmdutils

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"k8s.io/apimachinery/pkg/util/sets"

	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
)

const (
	workloadIdentityTemplateARNFlag = "workload-identity-template-arn"
	workloadIdentityProviderARNFlag = "workload-identity-provider-arn"
	enableWorkloadIdentityFlag      = "enable-workload-identity"
	disableWorkloadIdentityFlag     = "disable-workload-identity"
)

var (
	podIdentityAssociationFlagsIncompatibleWithConfigFile = []string{
		"cluster",
		"namespace",
		"service-account-name",
		"role-arn",
		"role-name",
		"permission-boundary-arn",
		"permission-policy-arn",
		"well-known-policies",
		"create-service-account",
		"target-role-arn",
		"disable-session-tags",
		"policy",
		workloadIdentityTemplateARNFlag,
		workloadIdentityProviderARNFlag,
	}
)

// NewCreatePodIdentityAssociationLoader will load config or use flags for 'eksctl create podidentityassociation'.
func NewCreatePodIdentityAssociationLoader(cmd *Cmd, podIdentityAssociation *api.PodIdentityAssociation) ClusterConfigLoader {
	l := newCommonClusterConfigLoader(cmd)

	l.flagsIncompatibleWithConfigFile = sets.New[string](podIdentityAssociationFlagsIncompatibleWithConfigFile...)

	l.validateWithConfigFile = func() error {
		return validatePodIdentityAssociationsForConfig(l.ClusterConfig, true)
	}

	l.validateWithoutConfigFile = func() error {
		if err := validatePodIdentityAssociation(l, PodIdentityAssociationOptions{
			Namespace:          podIdentityAssociation.Namespace,
			ServiceAccountName: podIdentityAssociation.ServiceAccountName,
		}); err != nil {
			return err
		}

		if podIdentityAssociation.RoleARN == "" &&
			len(podIdentityAssociation.PermissionPolicyARNs) == 0 &&
			!podIdentityAssociation.WellKnownPolicies.HasPolicy() {
			return fmt.Errorf("at least one of the following flags must be specified: --role-arn, --permission-policy-arns, --well-known-policies")
		}
		if podIdentityAssociation.RoleARN != "" {
			if len(podIdentityAssociation.PermissionPolicyARNs) > 0 {
				return fmt.Errorf("--permission-policy-arns cannot be specified when --role-arn is set")
			}
			if podIdentityAssociation.WellKnownPolicies.HasPolicy() {
				return fmt.Errorf("--well-known-policies cannot be specified when --role-arn is set")
			}
		}
		if err := validateWorkloadIdentityFlags(*podIdentityAssociation, true); err != nil {
			return err
		}

		l.ClusterConfig.IAM.PodIdentityAssociations = []api.PodIdentityAssociation{*podIdentityAssociation}
		return nil
	}

	return l
}

func NewGetPodIdentityAssociationLoader(cmd *Cmd, pia *api.PodIdentityAssociation) ClusterConfigLoader {
	l := newCommonClusterConfigLoader(cmd)

	l.flagsIncompatibleWithConfigFile = sets.New[string]("cluster")

	l.validateWithoutConfigFile = func() error {
		if cmd.ClusterConfig.Metadata.Name == "" {
			return ErrMustBeSet(ClusterNameFlag(cmd))
		}
		if pia.Namespace == "" && pia.ServiceAccountName != "" {
			return fmt.Errorf("--namespace must be set in order to specify --service-account-name")
		}
		return nil
	}

	l.validateWithConfigFile = func() error {
		if cmd.ClusterConfig.Metadata.Name == "" {
			return ErrMustBeSet(ClusterNameFlag(cmd))
		}
		return nil
	}

	return l
}

// PodIdentityAssociationOptions holds the options for deleting a pod identity association.
type PodIdentityAssociationOptions struct {
	// Namespace is the namespace the service account belongs to.
	Namespace string
	// ServiceAccountName is the name of the Kubernetes ServiceAccount.
	ServiceAccountName string
}

func validatePodIdentityAssociation(l *commonClusterConfigLoader, options PodIdentityAssociationOptions) error {
	if l.ClusterConfig.Metadata.Name == "" {
		return ErrMustBeSet(ClusterNameFlag(l.Cmd))
	}
	if options.Namespace == "" {
		return errors.New("--namespace is required")
	}
	if options.ServiceAccountName == "" {
		return errors.New("--service-account-name is required")
	}
	return nil
}

func validatePodIdentityAssociationsForConfig(clusterConfig *api.ClusterConfig, isCreate bool) error {
	if clusterConfig.IAM == nil || len(clusterConfig.IAM.PodIdentityAssociations) == 0 {
		return errors.New("no iam.podIdentityAssociations specified in the config file")
	}
	return validatePodIdentityAssociations(clusterConfig.IAM.PodIdentityAssociations, isCreate)
}

// workloadIdentityFlagNames rewrites the config file field names in the errors of api.ValidatePodIdentityWorkloadIdentityConfig
// into the names of the flags that set them. The validator is called with an empty path, so the field names start with a dot.
var workloadIdentityFlagNames = strings.NewReplacer(
	".workloadIdentityConfig.templateARN", "--"+workloadIdentityTemplateARNFlag,
	".workloadIdentityConfig.providerARN", "--"+workloadIdentityProviderARNFlag,
	".workloadIdentityConfig.enabled is true", "workload identity is enabled",
	"targetRoleARN", "--target-role-arn",
)

// validateWorkloadIdentityFlags validates the workload identity flags of `eksctl create/update podidentityassociation`
// with the same rules as the config file.
func validateWorkloadIdentityFlags(pia api.PodIdentityAssociation, isCreate bool) error {
	if err := api.ValidatePodIdentityWorkloadIdentityConfig(pia, "", isCreate); err != nil {
		return errors.New(workloadIdentityFlagNames.Replace(err.Error()))
	}
	return nil
}

func validatePodIdentityAssociations(podIdentityAssociations []api.PodIdentityAssociation, isCreate bool) error {
	for i, pia := range podIdentityAssociations {
		path := fmt.Sprintf("iam.podIdentityAssociations[%d]", i)
		if pia.Namespace == "" {
			return fmt.Errorf("%s.namespace must be set", path)
		}
		if pia.ServiceAccountName == "" {
			return fmt.Errorf("%s.serviceAccountName must be set", path)
		}
		if err := api.ValidatePodIdentityWorkloadIdentityConfig(pia, path, isCreate); err != nil {
			return err
		}

		if !isCreate {
			continue
		}

		if pia.RoleARN == "" &&
			len(pia.PermissionPolicy) == 0 &&
			len(pia.PermissionPolicyARNs) == 0 &&
			!pia.WellKnownPolicies.HasPolicy() {
			return fmt.Errorf("at least one of the following must be specified: %[1]s.roleARN, %[1]s.permissionPolicy, %[1]s.permissionPolicyARNs, %[1]s.wellKnownPolicies", path)
		}
		if pia.RoleARN != "" {
			makeIncompatibleFieldErr := func(fieldName string) error {
				return fmt.Errorf("%[1]s.%s cannot be specified when %[1]s.roleARN is set", path, fieldName)
			}
			if len(pia.PermissionPolicy) > 0 {
				return makeIncompatibleFieldErr("permissionPolicy")
			}
			if len(pia.PermissionPolicyARNs) > 0 {
				return makeIncompatibleFieldErr("permissionPolicyARNs")
			}
			if pia.WellKnownPolicies.HasPolicy() {
				return makeIncompatibleFieldErr("wellKnownPolicies")
			}
		}
	}
	return nil
}

// NewDeletePodIdentityAssociationLoader will load config or use flags for `eksctl delete podidentityassociation`.
func NewDeletePodIdentityAssociationLoader(cmd *Cmd, options PodIdentityAssociationOptions) ClusterConfigLoader {
	l := newCommonClusterConfigLoader(cmd)
	l.flagsIncompatibleWithConfigFile.Insert("namespace", "service-account-name")

	l.validateWithoutConfigFile = func() error {
		return validatePodIdentityAssociation(l, options)
	}

	l.validateWithConfigFile = func() error {
		return validatePodIdentityAssociationsForConfig(l.ClusterConfig, false)
	}
	return l
}

// UpdatePodIdentityAssociationOptions holds the options for updating a pod identity association.
type UpdatePodIdentityAssociationOptions struct {
	PodIdentityAssociationOptions
	// RoleARN is the IAM role ARN to be associated with the pod.
	RoleARN string
	// TargetRoleARN is the new target IAM role to associate with the service account.
	// This is used for cross-account pod identity access.
	TargetRoleARN *string
	// DisableSessionTags is a boolean flag to enable or disable session tags.
	// This is used for cross-account pod identity access.
	DisableSessionTags *bool
	// Policy is the optional policy that applies additional restrictions to this pod identity association beyond the IAM policies attached to the IAM role.
	Policy *string
	// WorkloadIdentityConfig is the IAM Workload Identity configuration to apply.
	WorkloadIdentityConfig *api.PodIdentityWorkloadIdentityConfig
}

// NewUpdatePodIdentityAssociationLoader will load config or use flags for `eksctl update podidentityassociation`.
func NewUpdatePodIdentityAssociationLoader(cmd *Cmd, options UpdatePodIdentityAssociationOptions) ClusterConfigLoader {
	l := newCommonClusterConfigLoader(cmd)
	l.flagsIncompatibleWithConfigFile.Insert("namespace", "service-account-name", "role-arn", "target-role-arn", "disable-session-tags", "policy",
		workloadIdentityTemplateARNFlag, workloadIdentityProviderARNFlag, enableWorkloadIdentityFlag, disableWorkloadIdentityFlag)

	l.validateWithoutConfigFile = func() error {
		if err := validatePodIdentityAssociation(l, options.PodIdentityAssociationOptions); err != nil {
			return err
		}
		if options.RoleARN == "" {
			return errors.New("--role-arn is required")
		}
		if flags := l.CobraCommand.Flags(); flags.Changed(enableWorkloadIdentityFlag) && flags.Changed(disableWorkloadIdentityFlag) {
			return fmt.Errorf("--%s and --%s cannot be used together", enableWorkloadIdentityFlag, disableWorkloadIdentityFlag)
		}
		return validateWorkloadIdentityFlags(api.PodIdentityAssociation{
			TargetRoleARN:          options.TargetRoleARN,
			WorkloadIdentityConfig: options.WorkloadIdentityConfig,
		}, false)
	}

	l.validateWithConfigFile = func() error {
		return validatePodIdentityAssociationsForConfig(l.ClusterConfig, false)
	}
	return l
}

// AddWorkloadIdentityFlags adds the IAM Workload Identity flags for `eksctl create/update podidentityassociation`.
// The resulting config, or nil if no workload identity flag was set, is passed to setConfig before the command runs.
// For create, specifying the ARNs enables workload identity; update additionally supports
// --enable-workload-identity and --disable-workload-identity, whose values are honoured, so
// --enable-workload-identity=false disables workload identity and --disable-workload-identity=false enables it.
func AddWorkloadIdentityFlags(cmd *Cmd, fs *pflag.FlagSet, isUpdate bool, setConfig func(*api.PodIdentityWorkloadIdentityConfig)) {
	var templateARN, providerARN string
	var enable, disable bool
	fs.StringVar(&templateARN, workloadIdentityTemplateARNFlag, "", "ARN of the IAM workload identity template (must be specified with --"+workloadIdentityProviderARNFlag+")")
	fs.StringVar(&providerARN, workloadIdentityProviderARNFlag, "", "ARN of the IAM Workload Identity provider (must be specified with --"+workloadIdentityTemplateARNFlag+")")
	if isUpdate {
		fs.BoolVar(&enable, enableWorkloadIdentityFlag, false, "Enable IAM Workload Identity for the pod identity association")
		fs.BoolVar(&disable, disableWorkloadIdentityFlag, false, "Disable IAM Workload Identity for the pod identity association; the template and provider ARNs are retained")
	}

	AddPreRun(cmd.CobraCommand, func(*cobra.Command, []string) {
		var config api.PodIdentityWorkloadIdentityConfig
		isSet := false
		if fs.Changed(workloadIdentityTemplateARNFlag) {
			config.TemplateARN = &templateARN
			isSet = true
		}
		if fs.Changed(workloadIdentityProviderARNFlag) {
			config.ProviderARN = &providerARN
			isSet = true
		}
		switch {
		case !isUpdate && isSet:
			config.Enabled = aws.Bool(true)
		case isUpdate && fs.Changed(enableWorkloadIdentityFlag):
			config.Enabled = aws.Bool(enable)
			isSet = true
		case isUpdate && fs.Changed(disableWorkloadIdentityFlag):
			config.Enabled = aws.Bool(!disable)
			isSet = true
		}
		if isSet {
			setConfig(&config)
		}
	})
}
