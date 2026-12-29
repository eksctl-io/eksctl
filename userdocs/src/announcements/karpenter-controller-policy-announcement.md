# Karpenter Controller Policy Scoping

As of [eksctl v0.235.0](https://github.com/eksctl-io/eksctl/releases/tag/v0.235.0), the IAM policy that eksctl creates
for the Karpenter controller follows the [Karpenter reference policy](https://karpenter.sh/docs/reference/cloudformation/).
`iam:PassRole` is only allowed for the node role created by eksctl (`eksctl-KarpenterNodeRole-<cluster-name>`), and
instance termination, launch template deletion, tagging, and instance profile management are limited to resources
that Karpenter has tagged for the cluster.

If an `EC2NodeClass` uses a role other than `eksctl-KarpenterNodeRole-<cluster-name>`, grant the Karpenter controller
role (`eksctl-<cluster-name>-iamservice-role`) `iam:PassRole` on that role.

## Updating the controller policy on existing clusters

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
   `iam:PassedToService`. If the cluster was created without `withSpotInterruptionQueue`, remove the statement with the `Sid` `AllowInterruptionQueueActions`.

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
            },
            "StringLike": {
              "aws:ResourceTag/karpenter.sh/provisioner-name": "*"
            }
          },
          "Effect": "Allow",
          "Resource": "arn:<partition>:ec2:<region>:*:instance/*"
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
            "ec2:CreateTags"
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
          "Resource": "arn:<partition>:ec2:<region>:*:instance/*"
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
          "Resource": "arn:<partition>:sqs:<region>:<account-id>:<cluster-name>",
          "Sid": "AllowInterruptionQueueActions"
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
