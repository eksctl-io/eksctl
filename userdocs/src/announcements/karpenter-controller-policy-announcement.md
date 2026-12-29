# Karpenter Controller Policy Scoping

As of [eksctl v0.235.0](https://github.com/eksctl-io/eksctl/releases/tag/v0.235.0), the IAM policy that eksctl creates
for the Karpenter controller follows the [Karpenter reference policy](https://karpenter.sh/docs/reference/cloudformation/).
`iam:PassRole` is only allowed for the node role created by eksctl (`eksctl-KarpenterNodeRole-<cluster-name>`), and
instance termination, launch template deletion, tagging, and instance profile management are limited to resources
that Karpenter has tagged for the cluster.

If an `EC2NodeClass` uses a role other than `eksctl-KarpenterNodeRole-<cluster-name>`, grant the Karpenter controller
role (`eksctl-<cluster-name>-iamservice-role`) `iam:PassRole` on that role.

Clusters whose Karpenter stack was created by an earlier eksctl release keep the earlier policy. To update the policy
on those clusters, see
[Updating the controller policy on existing clusters](../usage/eksctl-karpenter.md#updating-the-controller-policy-on-existing-clusters).
