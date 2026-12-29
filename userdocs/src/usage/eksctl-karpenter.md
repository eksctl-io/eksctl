# Karpenter Support

`eksctl` provides support for adding [Karpenter](https://karpenter.sh/) to a newly created cluster. It will create all the necessary
prerequisites outlined in Karpenter's [Getting Started](https://karpenter.sh/docs/getting-started/) section including installing
Karpenter itself using Helm. We currently support installing versions `0.28.0+`. See the [Karpenter compatibility](https://karpenter.sh/docs/upgrading/compatibility/) section for further details.

The following cluster configuration outlines a typical Karpenter installation:

```yaml
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: cluster-with-karpenter
  region: us-west-2
  version: '1.32' # requires a version of Kubernetes compatible with Karpenter
  tags:
    karpenter.sh/discovery: cluster-with-karpenter # here, it is set to the cluster name
iam:
  withOIDC: true # required

karpenter:
  version: '1.2.1' # Exact version should be specified according to the Karpenter compatibility matrix

managedNodeGroups:
  - name: managed-ng-1
    minSize: 1
    maxSize: 2
    desiredCapacity: 1
```

The version is Karpenter's version as it can be found in their Helm Repository. The following options are also available
to be set:

```yaml
karpenter:
  version: '1.2.1'
  createServiceAccount: true # default is false; see note below on its meaning
  defaultInstanceProfile: 'KarpenterNodeInstanceProfile' # default is to use the IAM instance profile created by eksctl
  withSpotInterruptionQueue: true # adds all required policies and rules for supporting Spot Interruption Queue, default is false
```

### `createServiceAccount`

This flag controls *which component* creates the `karpenter` service account in
the `karpenter` namespace. It does **not** prevent the service account from
being created — a `karpenter` service account will always exist on the cluster
after installation.

* `createServiceAccount: false` (default) — eksctl creates both the IAM role
  (via an `iamserviceaccount` CloudFormation stack) and the Kubernetes service
  account, and installs the Karpenter Helm chart with
  `serviceAccount.create=false` so the chart reuses the existing service
  account.
* `createServiceAccount: true` — eksctl creates only the IAM role and installs
  the Helm chart with `serviceAccount.create=true`, letting the chart create
  the service account (annotated with the IAM role ARN for IRSA).

Either mode results in a working `karpenter` service account; the choice
affects only which tool owns the Kubernetes object.

OIDC must be defined in order to install Karpenter.

Once Karpenter is successfully installed, add [NodePool(s)](https://karpenter.sh/docs/concepts/nodepools/) and [NodeClass(es)](https://karpenter.sh/docs/concepts/nodeclasses/) to allow Karpenter
to start adding nodes to the cluster.

The NodePool's `nodeClassRef` section must match the name of an `EC2NodeClass`. For example:

```yaml
apiVersion: karpenter.sh/v1
kind: NodePool
metadata:
  name: example
  annotations:
    kubernetes.io/description: "Example NodePool"
spec:
  template:
    spec:
      requirements:
        - key: kubernetes.io/arch
          operator: In
          values: ["amd64"]
        - key: kubernetes.io/os
          operator: In
          values: ["linux"]
        - key: karpenter.sh/capacity-type
          operator: In
          values: ["on-demand"]
        - key: karpenter.k8s.aws/instance-category
          operator: In
          values: ["c", "m", "r"]
        - key: karpenter.k8s.aws/instance-generation
          operator: Gt
          values: ["2"]
      nodeClassRef:
        group: karpenter.k8s.aws
        kind: EC2NodeClass
        name: example # must match the name of an EC2NodeClass
```

```yaml
apiVersion: karpenter.k8s.aws/v1
kind: EC2NodeClass
metadata:
  name: example
  annotations:
    kubernetes.io/description: "Example EC2NodeClass"
spec:
  role: "eksctl-KarpenterNodeRole-${CLUSTER_NAME}" # replace with your cluster name
  subnetSelectorTerms:
    - tags:
        karpenter.sh/discovery: "${CLUSTER_NAME}" # replace with your cluster name
  securityGroupSelectorTerms:
    - tags:
        karpenter.sh/discovery: "${CLUSTER_NAME}" # replace with your cluster name
  amiSelectorTerms:
    - alias: al2023@latest # Amazon Linux 2023
```

Note that you must specify one of `role` or `instanceProfile` for lauch nodes. If you choose to use `instanceProfile`
the name of the profile created by `eksctl` follows the pattern: `eksctl-KarpenterNodeInstanceProfile-<cluster-name>`.

The IAM policy that `eksctl` attaches to the Karpenter controller follows the
[Karpenter reference policy](https://karpenter.sh/docs/reference/cloudformation/): `iam:PassRole` is only allowed for the
node role created by `eksctl` (`eksctl-KarpenterNodeRole-<cluster-name>`), and instance termination, launch template deletion,
tagging and instance profile management are limited to resources Karpenter has tagged for this cluster. If an `EC2NodeClass`
uses a different `role`, or an `instanceProfile` that contains a different role, grant the Karpenter controller role
(`eksctl-<cluster-name>-iamservice-role`) `iam:PassRole` on that role as well.
See the [Karpenter Controller Policy Scoping](../announcements/karpenter-controller-policy-announcement.md) announcement.

### Updating the controller policy on existing clusters

`eksctl` creates the controller policy only when it creates the Karpenter stack. The scoped policy is created by
`eksctl` 0.235.0 and later. Clusters whose Karpenter stack was created by an earlier `eksctl` release keep the earlier
policy, which grants the controller's actions on all resources.

To find the `eksctl` version that created the Karpenter stack, run:

```console
aws cloudformation describe-stacks --region <region> --stack-name eksctl-<cluster-name>-karpenter \
  --query "Stacks[0].Tags[?Key=='alpha.eksctl.io/eksctl-version'].Value" --output text
```

If the version is earlier than 0.235.0, replace the policy document:

1. Save the following document as `karpenter-controller-policy.json`. Replace `<partition>` (for example `aws`),
   `<region>`, `<account-id>` and `<cluster-name>`. In the China regions, use `ec2.amazonaws.com.cn` for
   `iam:PassedToService`. If the cluster was created without `withSpotInterruptionQueue`, remove the last statement.

    ```json
    {
      "Statement": [
        {
          "Action": [
            "ec2:CreateFleet",
            "ec2:CreateLaunchTemplate",
            "ec2:DescribeAvailabilityZones",
            "ec2:DescribeInstanceTypeOfferings",
            "ec2:DescribeInstanceTypes",
            "ec2:DescribeInstances",
            "ec2:DescribeLaunchTemplates",
            "ec2:DescribeSecurityGroups",
            "ec2:DescribeSubnets",
            "ec2:RunInstances",
            "ec2:DescribeImages",
            "ec2:DescribeSpotPriceHistory",
            "ec2:DescribeCapacityReservations",
            "iam:CreateServiceLinkedRole",
            "iam:GetInstanceProfile",
            "iam:ListInstanceProfiles",
            "iam:ListInstanceProfilesForRole",
            "eks:DescribeCluster",
            "ssm:GetParameter",
            "pricing:GetProducts"
          ],
          "Effect": "Allow",
          "Resource": "*"
        },
        {
          "Action": [
            "ec2:CreateTags"
          ],
          "Condition": {
            "StringEquals": {
              "ec2:CreateAction": [
                "RunInstances",
                "CreateFleet",
                "CreateLaunchTemplate"
              ]
            }
          },
          "Effect": "Allow",
          "Resource": "*",
          "Sid": "AllowScopedResourceCreationTagging"
        },
        {
          "Action": [
            "ec2:CreateTags"
          ],
          "Condition": {
            "StringEquals": {
              "aws:ResourceTag/kubernetes.io/cluster/<cluster-name>": "owned"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:ec2:<region>:*:instance/*",
          "Sid": "AllowScopedResourceTagging"
        },
        {
          "Action": [
            "ec2:TerminateInstances",
            "ec2:DeleteLaunchTemplate"
          ],
          "Condition": {
            "StringEquals": {
              "aws:ResourceTag/kubernetes.io/cluster/<cluster-name>": "owned"
            },
            "StringLike": {
              "aws:ResourceTag/karpenter.sh/provisioner-name": "*"
            }
          },
          "Effect": "Allow",
          "Resource": [
            "arn:<partition>:ec2:<region>:*:instance/*",
            "arn:<partition>:ec2:<region>:*:launch-template/*"
          ]
        },
        {
          "Action": [
            "ec2:TerminateInstances",
            "ec2:DeleteLaunchTemplate"
          ],
          "Condition": {
            "StringEquals": {
              "aws:ResourceTag/kubernetes.io/cluster/<cluster-name>": "owned"
            },
            "StringLike": {
              "aws:ResourceTag/karpenter.sh/nodepool": "*"
            }
          },
          "Effect": "Allow",
          "Resource": [
            "arn:<partition>:ec2:<region>:*:instance/*",
            "arn:<partition>:ec2:<region>:*:launch-template/*"
          ]
        },
        {
          "Action": [
            "ec2:DeleteLaunchTemplate"
          ],
          "Condition": {
            "StringEquals": {
              "aws:ResourceTag/karpenter.k8s.aws/cluster": "<cluster-name>"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:ec2:<region>:*:launch-template/*",
          "Sid": "AllowScopedLaunchTemplateDeletion"
        },
        {
          "Action": [
            "iam:PassRole"
          ],
          "Condition": {
            "StringEquals": {
              "iam:PassedToService": [
                "ec2.amazonaws.com"
              ]
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:iam::<account-id>:role/eksctl-KarpenterNodeRole-<cluster-name>",
          "Sid": "AllowPassingInstanceRole"
        },
        {
          "Action": [
            "iam:CreateInstanceProfile"
          ],
          "Condition": {
            "StringEquals": {
              "aws:RequestTag/kubernetes.io/cluster/<cluster-name>": "owned",
              "aws:RequestTag/topology.kubernetes.io/region": "<region>"
            },
            "StringLike": {
              "aws:RequestTag/karpenter.k8s.aws/ec2nodeclass": "*"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:iam::<account-id>:instance-profile/*",
          "Sid": "AllowScopedInstanceProfileCreationActions"
        },
        {
          "Action": [
            "iam:TagInstanceProfile"
          ],
          "Condition": {
            "StringEquals": {
              "aws:RequestTag/kubernetes.io/cluster/<cluster-name>": "owned",
              "aws:RequestTag/topology.kubernetes.io/region": "<region>",
              "aws:ResourceTag/kubernetes.io/cluster/<cluster-name>": "owned",
              "aws:ResourceTag/topology.kubernetes.io/region": "<region>"
            },
            "StringLike": {
              "aws:RequestTag/karpenter.k8s.aws/ec2nodeclass": "*",
              "aws:ResourceTag/karpenter.k8s.aws/ec2nodeclass": "*"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:iam::<account-id>:instance-profile/*",
          "Sid": "AllowScopedInstanceProfileTagActions"
        },
        {
          "Action": [
            "iam:AddRoleToInstanceProfile",
            "iam:RemoveRoleFromInstanceProfile",
            "iam:DeleteInstanceProfile"
          ],
          "Condition": {
            "StringEquals": {
              "aws:ResourceTag/kubernetes.io/cluster/<cluster-name>": "owned",
              "aws:ResourceTag/topology.kubernetes.io/region": "<region>"
            },
            "StringLike": {
              "aws:ResourceTag/karpenter.k8s.aws/ec2nodeclass": "*"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:iam::<account-id>:instance-profile/*",
          "Sid": "AllowScopedInstanceProfileActions"
        },
        {
          "Action": [
            "sqs:DeleteMessage",
            "sqs:GetQueueAttributes",
            "sqs:GetQueueUrl",
            "sqs:ReceiveMessage"
          ],
          "Effect": "Allow",
          "Resource": "arn:<partition>:sqs:<region>:<account-id>:<cluster-name>"
        }
      ],
      "Version": "2012-10-17"
    }
    ```

2. If an `EC2NodeClass` uses a role other than `eksctl-KarpenterNodeRole-<cluster-name>`, grant `iam:PassRole` on
   that role first, as described above.

3. Create a new default version of the policy:

    ```console
    aws iam create-policy-version \
      --policy-arn arn:<partition>:iam::<account-id>:policy/eksctl-KarpenterControllerPolicy-<cluster-name> \
      --policy-document file://karpenter-controller-policy.json \
      --set-as-default
    ```

    A managed policy can have at most five versions. If the command fails with `LimitExceeded`, list the versions with
    `aws iam list-policy-versions` and delete a version that is not the default with `aws iam delete-policy-version`.

The policy belongs to the CloudFormation stack `eksctl-<cluster-name>-karpenter`, so CloudFormation drift detection
reports this change as drift.

## Automatic Security Group Tagging

`eksctl` automatically tags the cluster's shared node security group with `karpenter.sh/discovery` when both Karpenter is enabled (`karpenter.version` specified) and the `karpenter.sh/discovery` tag exists in `metadata.tags`. This enables AWS Load Balancer Controller compatibility.
