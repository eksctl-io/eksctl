package builder

import (
	"fmt"

	gfn "github.com/weaveworks/eksctl/pkg/goformation/cloudformation"
	gfnevents "github.com/weaveworks/eksctl/pkg/goformation/cloudformation/events"
	gfniam "github.com/weaveworks/eksctl/pkg/goformation/cloudformation/iam"
	gfnsqs "github.com/weaveworks/eksctl/pkg/goformation/cloudformation/sqs"
	gfnt "github.com/weaveworks/eksctl/pkg/goformation/cloudformation/types"

	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"k8s.io/apimachinery/pkg/util/sets"

	api "github.com/weaveworks/eksctl/pkg/apis/eksctl.io/v1alpha5"
	cft "github.com/weaveworks/eksctl/pkg/cfn/template"
)

const (
	// KarpenterNodeRoleName is the name of the role for nodes.
	KarpenterNodeRoleName = "KarpenterNodeRole"
	// KarpenterManagedPolicy managed policy name.
	KarpenterManagedPolicy = "KarpenterControllerPolicy"
	// KarpenterNodeInstanceProfile is the name of node instance profile.
	KarpenterNodeInstanceProfile = "KarpenterNodeInstanceProfile"
	// KarpenterInterruptionQueue is the name of the interruption queue
	KarpenterInterruptionQueue = "KarpenterInterruptionQueue"
	// KarpenterInterruptionQueuePolicy interruption queue policy name
	KarpenterInterruptionQueuePolicy = "KarpenterInterruptionQueuePolicy"
	// KarpenterInterruptionQueueTarget interruption queue target ID
	KarpenterInterruptionQueueTarget = "KarpenterInterruptionQueueTarget"
)

const (
	// actions
	// EC2
	ec2CreateFleet                   = "ec2:CreateFleet"
	ec2CreateLaunchTemplate          = "ec2:CreateLaunchTemplate"
	ec2CreateTags                    = "ec2:CreateTags"
	ec2DescribeAvailabilityZones     = "ec2:DescribeAvailabilityZones"
	ec2DescribeInstanceTypeOfferings = "ec2:DescribeInstanceTypeOfferings"
	ec2DescribeInstanceTypes         = "ec2:DescribeInstanceTypes"
	ec2DescribeInstances             = "ec2:DescribeInstances"
	ec2DescribeLaunchTemplates       = "ec2:DescribeLaunchTemplates"
	ec2DescribeSecurityGroups        = "ec2:DescribeSecurityGroups"
	ec2DescribeSubnets               = "ec2:DescribeSubnets"
	ec2DeleteLaunchTemplate          = "ec2:DeleteLaunchTemplate"
	ec2RunInstances                  = "ec2:RunInstances"
	ec2TerminateInstances            = "ec2:TerminateInstances"
	ec2DescribeImages                = "ec2:DescribeImages"
	ec2DescribeSpotPriceHistory      = "ec2:DescribeSpotPriceHistory"
	ec2DescribeCapacityReservations  = "ec2:DescribeCapacityReservations"
	// IAM
	iamPassRole                      = "iam:PassRole"
	iamCreateServiceLinkedRole       = "iam:CreateServiceLinkedRole"
	iamGetInstanceProfile            = "iam:GetInstanceProfile"
	iamCreateInstanceProfile         = "iam:CreateInstanceProfile"
	iamDeleteInstanceProfile         = "iam:DeleteInstanceProfile"
	iamTagInstanceProfile            = "iam:TagInstanceProfile"
	iamAddRoleToInstanceProfile      = "iam:AddRoleToInstanceProfile"
	iamRemoveRoleFromInstanceProfile = "iam:RemoveRoleFromInstanceProfile"
	iamListInstanceProfiles          = "iam:ListInstanceProfiles"
	iamListInstanceProfilesForRole   = "iam:ListInstanceProfilesForRole"
	// EKS
	eksDescribeCluster = "eks:DescribeCluster"
	// SSM
	ssmGetParameter = "ssm:GetParameter"
	// Pricing
	pricingGetProducts = "pricing:GetProducts"
	// SQS
	sqsDeleteMessage      = "sqs:DeleteMessage"
	sqsGetQueueAttributes = "sqs:GetQueueAttributes"
	sqsGetQueueURL        = "sqs:GetQueueUrl"
	sqsReceiveMessage     = "sqs:ReceiveMessage"
	sqsSendMessage        = "sqs:SendMessage"
)

const (
	ScheduledChangeRule     = "ScheduledChangeRule"
	SpotInterruptionRule    = "SpotInterruptionRule"
	RebalanceRule           = "RebalanceRule"
	InstanceStateChangeRule = "InstanceStateChangeRule"

	eventsService = "events.amazonaws.com"
	sqsService    = "sqs.amazonaws.com"

	awsHealth = "aws.health"
	awsEC2    = "aws.ec2"

	defaultMessageRetentionPeriod = 300
)

// KarpenterResourceSet stores the resource information of the Karpenter stack
type KarpenterResourceSet struct {
	rs                  *resourceSet
	clusterSpec         *api.ClusterConfig
	instanceProfileName string
}

// NewKarpenterResourceSet returns a resource set for a Karpenter embedded in a cluster config
func NewKarpenterResourceSet(spec *api.ClusterConfig, instanceProfileName string) *KarpenterResourceSet {
	return &KarpenterResourceSet{
		rs:                  newResourceSet(),
		clusterSpec:         spec,
		instanceProfileName: instanceProfileName,
	}
}

// AddAllResources adds all the information about Karpenter to the resource set
func (k *KarpenterResourceSet) AddAllResources() error {
	k.rs.template.Description = fmt.Sprintf("Karpenter Stack %s", templateDescriptionSuffix)
	return k.addResourcesForKarpenter()
}

// RenderJSON returns the rendered JSON
func (k *KarpenterResourceSet) RenderJSON() ([]byte, error) {
	return k.rs.renderJSON()
}

// Template returns the CloudFormation template
func (k *KarpenterResourceSet) Template() gfn.Template {
	return *k.rs.template
}

func (k *KarpenterResourceSet) newResource(name string, resource gfn.Resource) *gfnt.Value {
	return k.rs.newResource(name, resource)
}

func (k *KarpenterResourceSet) addResourcesForKarpenter() error {
	managedPolicyNames := sets.New[string]()
	managedPolicyNames.Insert(iamPolicyAmazonEKSWorkerNodePolicy,
		iamPolicyAmazonEKSCNIPolicy,
		iamPolicyAmazonEC2ContainerRegistryPullOnly,
		iamPolicyAmazonSSMManagedInstanceCore,
	)
	k.Template().Mappings[servicePrincipalPartitionMapName] = api.Partitions.ServicePrincipalPartitionMappings()
	roleName := gfnt.NewString(fmt.Sprintf("eksctl-%s-%s", KarpenterNodeRoleName, k.clusterSpec.Metadata.Name))
	role := gfniam.Role{
		RoleName:                 roleName,
		Path:                     gfnt.NewString("/"),
		AssumeRolePolicyDocument: cft.MakeAssumeRolePolicyDocumentForServices(MakeServiceRef("EC2")),
		ManagedPolicyArns:        gfnt.NewSlice(makePolicyARNs(sets.List(managedPolicyNames)...)...),
	}

	if api.IsSetAndNonEmptyString(k.clusterSpec.IAM.ServiceRolePermissionsBoundary) {
		role.PermissionsBoundary = gfnt.NewString(*k.clusterSpec.IAM.ServiceRolePermissionsBoundary)
	}

	roleRef := k.newResource(KarpenterNodeRoleName, &role)

	instanceProfile := gfniam.InstanceProfile{
		InstanceProfileName: gfnt.NewString(k.instanceProfileName),
		Path:                gfnt.NewString("/"),
		Roles:               gfnt.NewSlice(roleRef),
	}
	k.newResource(KarpenterNodeInstanceProfile, &instanceProfile)

	managedPolicyName := gfnt.NewString(fmt.Sprintf("eksctl-%s-%s", KarpenterManagedPolicy, k.clusterSpec.Metadata.Name))
	rolePolicyStatements := k.makeControllerPolicyStatements()

	if api.IsEnabled(k.clusterSpec.Karpenter.WithSpotInterruptionQueue) {
		rolePolicyStatements = append(rolePolicyStatements, cft.MapOfInterfaces{
			"Sid":      "AllowInterruptionQueueActions",
			"Effect":   effectAllow,
			"Resource": gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
			"Action": []string{
				sqsDeleteMessage,
				sqsGetQueueAttributes,
				sqsGetQueueURL,
				sqsReceiveMessage,
			},
		})
		k.addSpotInterruptionQueueWithRules()
	}

	managedPolicy := gfniam.ManagedPolicy{
		ManagedPolicyName: managedPolicyName,
		PolicyDocument:    cft.MakePolicyDocument(rolePolicyStatements...),
	}
	k.newResource(KarpenterManagedPolicy, &managedPolicy)

	return nil
}

// makeControllerPolicyStatements returns the IAM statements for the Karpenter controller.
// Mutating actions are scoped to resources Karpenter itself creates for this cluster, following
// the upstream Karpenter reference policy. The tag conditions only rely on tags that every
// supported Karpenter version (>= v0.20.0) applies:
//   - instances: kubernetes.io/cluster/<cluster>=owned, plus karpenter.sh/provisioner-name (< v0.32)
//     or karpenter.sh/nodepool (>= v0.32)
//   - launch templates: karpenter.k8s.aws/cluster=<cluster> (< v1.1), or the same tags as instances (>= v1.1)
//   - instance profiles (only managed by Karpenter >= v0.32): kubernetes.io/cluster/<cluster>=owned,
//     topology.kubernetes.io/region=<region> and karpenter.k8s.aws/ec2nodeclass
func (k *KarpenterResourceSet) makeControllerPolicyStatements() []cft.MapOfInterfaces {
	clusterName := k.clusterSpec.Metadata.Name
	clusterOwnedTag := fmt.Sprintf("kubernetes.io/cluster/%s", clusterName)
	resourceTag := func(key string) string { return "aws:ResourceTag/" + key }
	requestTag := func(key string) string { return "aws:RequestTag/" + key }
	ec2ARN := func(resourceType string) *gfnt.Value {
		return gfnt.MakeFnSubString(fmt.Sprintf("arn:${%s}:ec2:${%s}:*:%s/*", gfnt.Partition, gfnt.Region, resourceType))
	}
	instanceProfileARN := gfnt.MakeFnSubString(fmt.Sprintf("arn:${%s}:iam::${%s}:instance-profile/*", gfnt.Partition, gfnt.AccountID))

	statements := []cft.MapOfInterfaces{
		{
			// Read-only and resource-creating actions. Escalation through RunInstances/CreateFleet is
			// prevented by scoping iam:PassRole below, and tags applied at launch only touch new resources.
			"Effect":   effectAllow,
			"Resource": resourceAll,
			"Action": []string{
				ec2CreateFleet,
				ec2CreateLaunchTemplate,
				ec2DescribeAvailabilityZones,
				ec2DescribeInstanceTypeOfferings,
				ec2DescribeInstanceTypes,
				ec2DescribeInstances,
				ec2DescribeLaunchTemplates,
				ec2DescribeSecurityGroups,
				ec2DescribeSubnets,
				ec2RunInstances,
				ec2DescribeImages,
				ec2DescribeSpotPriceHistory,
				ec2DescribeCapacityReservations,
				iamCreateServiceLinkedRole,
				iamGetInstanceProfile,
				iamListInstanceProfiles,
				iamListInstanceProfilesForRole,
				eksDescribeCluster,
				ssmGetParameter,
				pricingGetProducts,
			},
		},
		{
			"Sid":      "AllowScopedResourceCreationTagging",
			"Effect":   effectAllow,
			"Resource": resourceAll,
			"Action":   []string{ec2CreateTags},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					"ec2:CreateAction": []string{"RunInstances", "CreateFleet", "CreateLaunchTemplate"},
				},
			},
		},
	}

	// Post-launch tagging, termination and launch template deletion require the owner tag that Karpenter applies at
	// launch, so the controller cannot tag other cluster-owned instances and then terminate them.
	for _, ownerTag := range []string{"karpenter.sh/provisioner-name", "karpenter.sh/nodepool"} {
		statements = append(statements, cft.MapOfInterfaces{
			"Effect":   effectAllow,
			"Resource": ec2ARN("instance"),
			"Action":   []string{ec2CreateTags},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					resourceTag(clusterOwnedTag): "owned",
				},
				"StringLike": cft.MapOfInterfaces{
					resourceTag(ownerTag): "*",
				},
			},
		}, cft.MapOfInterfaces{
			"Effect":   effectAllow,
			"Resource": []*gfnt.Value{ec2ARN("instance"), ec2ARN("launch-template")},
			"Action":   []string{ec2TerminateInstances, ec2DeleteLaunchTemplate},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					resourceTag(clusterOwnedTag): "owned",
				},
				"StringLike": cft.MapOfInterfaces{
					resourceTag(ownerTag): "*",
				},
			},
		})
	}

	return append(statements,
		cft.MapOfInterfaces{
			// Karpenter < v1.1 tags launch templates with karpenter.k8s.aws/cluster only.
			"Sid":      "AllowScopedLaunchTemplateDeletion",
			"Effect":   effectAllow,
			"Resource": ec2ARN("launch-template"),
			"Action":   []string{ec2DeleteLaunchTemplate},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					resourceTag("karpenter.k8s.aws/cluster"): clusterName,
				},
			},
		},
		cft.MapOfInterfaces{
			"Sid":      "AllowPassingInstanceRole",
			"Effect":   effectAllow,
			"Resource": gfnt.MakeFnGetAttString(KarpenterNodeRoleName, "Arn"),
			"Action":   []string{iamPassRole},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					"iam:PassedToService": []interface{}{"ec2.amazonaws.com", MakeServiceRef("EC2")},
				},
			},
		},
		cft.MapOfInterfaces{
			"Sid":      "AllowScopedInstanceProfileCreationActions",
			"Effect":   effectAllow,
			"Resource": instanceProfileARN,
			"Action":   []string{iamCreateInstanceProfile},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					requestTag(clusterOwnedTag):                 "owned",
					requestTag("topology.kubernetes.io/region"): gfnt.RefRegion,
				},
				"StringLike": cft.MapOfInterfaces{
					requestTag("karpenter.k8s.aws/ec2nodeclass"): "*",
				},
			},
		},
		cft.MapOfInterfaces{
			"Sid":      "AllowScopedInstanceProfileTagActions",
			"Effect":   effectAllow,
			"Resource": instanceProfileARN,
			"Action":   []string{iamTagInstanceProfile},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					resourceTag(clusterOwnedTag):                 "owned",
					resourceTag("topology.kubernetes.io/region"): gfnt.RefRegion,
					requestTag(clusterOwnedTag):                  "owned",
					requestTag("topology.kubernetes.io/region"):  gfnt.RefRegion,
				},
				"StringLike": cft.MapOfInterfaces{
					resourceTag("karpenter.k8s.aws/ec2nodeclass"): "*",
					requestTag("karpenter.k8s.aws/ec2nodeclass"):  "*",
				},
			},
		},
		cft.MapOfInterfaces{
			"Sid":      "AllowScopedInstanceProfileActions",
			"Effect":   effectAllow,
			"Resource": instanceProfileARN,
			"Action": []string{
				iamAddRoleToInstanceProfile,
				iamRemoveRoleFromInstanceProfile,
				iamDeleteInstanceProfile,
			},
			"Condition": cft.MapOfInterfaces{
				"StringEquals": cft.MapOfInterfaces{
					resourceTag(clusterOwnedTag):                 "owned",
					resourceTag("topology.kubernetes.io/region"): gfnt.RefRegion,
				},
				"StringLike": cft.MapOfInterfaces{
					resourceTag("karpenter.k8s.aws/ec2nodeclass"): "*",
				},
			},
		},
	)
}

func (k *KarpenterResourceSet) addSpotInterruptionQueueWithRules() {
	interruptionQueue := gfnsqs.Queue{
		QueueName:              gfnt.NewString(k.clusterSpec.Metadata.Name),
		MessageRetentionPeriod: gfnt.NewInteger(defaultMessageRetentionPeriod),
	}
	queueRef := k.newResource(KarpenterInterruptionQueue, &interruptionQueue)

	queuePolicyStatements := cft.MapOfInterfaces{
		"Effect": effectAllow,
		"Principal": cft.MapOfInterfaces{
			"Service": cft.SliceOfInterfaces{
				eventsService,
				sqsService,
			},
		},
		"Resource": gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
		"Action": []string{
			sqsSendMessage,
		},
	}
	interruptionQueuePolicy := gfnsqs.QueuePolicy{
		Queues:         gfnt.NewSlice(queueRef),
		PolicyDocument: cft.MakePolicyDocument(queuePolicyStatements),
	}
	k.newResource(KarpenterInterruptionQueuePolicy, &interruptionQueuePolicy)

	scheduledChangeRule := gfnevents.Rule{
		EventPattern: cft.MapOfInterfaces{
			"source":      gfnt.NewSlice(gfnt.NewString(awsHealth)),
			"detail-type": gfnt.NewSlice(gfnt.NewString("AWS Health Event")),
		},
		Targets: []gfnevents.Rule_Target{
			{
				Id:  gfnt.NewString(KarpenterInterruptionQueueTarget),
				Arn: gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
			},
		},
	}
	k.newResource(ScheduledChangeRule, &scheduledChangeRule)

	spotInterruptionRule := gfnevents.Rule{
		EventPattern: cft.MapOfInterfaces{
			"source":      gfnt.NewSlice(gfnt.NewString(awsEC2)),
			"detail-type": gfnt.NewSlice(gfnt.NewString("EC2 Spot Instance Interruption Warning")),
		},
		Targets: []gfnevents.Rule_Target{
			{
				Id:  gfnt.NewString(KarpenterInterruptionQueueTarget),
				Arn: gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
			},
		},
	}
	k.newResource(SpotInterruptionRule, &spotInterruptionRule)

	rebalanceRule := gfnevents.Rule{
		EventPattern: cft.MapOfInterfaces{
			"source":      gfnt.NewSlice(gfnt.NewString(awsEC2)),
			"detail-type": gfnt.NewSlice(gfnt.NewString("EC2 Instance Rebalance Recommendation")),
		},
		Targets: []gfnevents.Rule_Target{
			{
				Id:  gfnt.NewString(KarpenterInterruptionQueueTarget),
				Arn: gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
			},
		},
	}
	k.newResource(RebalanceRule, &rebalanceRule)

	instanceStateChangeRule := gfnevents.Rule{
		EventPattern: cft.MapOfInterfaces{
			"source":      gfnt.NewSlice(gfnt.NewString(awsEC2)),
			"detail-type": gfnt.NewSlice(gfnt.NewString("EC2 Instance State-change Notification")),
		},
		Targets: []gfnevents.Rule_Target{
			{
				Id:  gfnt.NewString(KarpenterInterruptionQueueTarget),
				Arn: gfnt.MakeFnGetAtt(KarpenterInterruptionQueue, gfnt.NewString("Arn")),
			},
		},
	}
	k.newResource(InstanceStateChangeRule, &instanceStateChangeRule)
}

// WithIAM implements the ResourceSet interface
func (k *KarpenterResourceSet) WithIAM() bool {
	// eksctl does not support passing pre-created IAM instance roles to Managed Nodes,
	// so the IAM capability is always required
	return true
}

// WithNamedIAM implements the ResourceSet interface
func (k *KarpenterResourceSet) WithNamedIAM() bool {
	return true
}

// GetAllOutputs collects all outputs of the nodegroup
func (k *KarpenterResourceSet) GetAllOutputs(stack types.Stack) error {
	return k.rs.GetAllOutputs(stack)
}
