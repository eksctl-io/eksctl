"""
Unit tests for beta.py, the CloudFormation custom resource handler that eksctl uses
with a non-production EKS endpoint. boto3 and cfnresponse are faked, so no AWS access
is needed. TestBetaLambda in pkg/cfn/builder/beta_lambda_test.go runs them.
"""
import importlib.util
import os
import sys
import types
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))


class ResourceNotFoundException(Exception):
    pass


class FakeContext:
    """Lambda context whose remaining time drops by poll_cost_millis on every call."""

    def __init__(self, remaining_millis=900 * 1000, poll_cost_millis=0):
        self.remaining_millis = remaining_millis
        self.poll_cost_millis = poll_cost_millis

    def get_remaining_time_in_millis(self):
        self.remaining_millis -= self.poll_cost_millis
        return self.remaining_millis


class FakeEKS:
    """
    Fake EKS client. Created resources are ACTIVE immediately. A deleted cluster or node
    group stays DELETING for delete_polls describe calls before it disappears.
    """
    exceptions = types.SimpleNamespace(ResourceNotFoundException=ResourceNotFoundException)

    def __init__(self):
        self.clusters = {}
        self.nodegroups = {}
        self.access_entries = set()
        self.delete_polls = 2
        self.calls = []
        self.requests = {}

    def _describe(self, store, key):
        if key not in store:
            raise ResourceNotFoundException(f"{key} not found")
        item = store[key]
        if item["status"] == "DELETING":
            if item["polls_left"] == 0:
                del store[key]
                raise ResourceNotFoundException(f"{key} not found")
            item["polls_left"] -= 1
        return item

    def _delete(self, store, key):
        if key not in store:
            raise ResourceNotFoundException(f"{key} not found")
        store[key] = {"status": "DELETING", "polls_left": self.delete_polls}

    def describe_cluster(self, name):
        self.calls.append("describe_cluster")
        status = self._describe(self.clusters, name)["status"]
        return {"cluster": {
            "name": name, "status": status, "arn": f"arn:cluster/{name}", "endpoint": "https://example.com",
            "resourcesVpcConfig": {"clusterSecurityGroupId": "sg-1"}, "certificateAuthority": {"data": "ca"},
        }}

    def create_cluster(self, **request):
        self.requests["create_cluster"] = request
        self.clusters[request["name"]] = {"status": "ACTIVE"}
        return self.describe_cluster(request["name"])

    def delete_cluster(self, name):
        self.calls.append("delete_cluster")
        self._delete(self.clusters, name)

    def describe_nodegroup(self, clusterName, nodegroupName):
        self.calls.append("describe_nodegroup")
        if clusterName not in self.clusters:
            raise ResourceNotFoundException(f"{clusterName} not found")
        status = self._describe(self.nodegroups, (clusterName, nodegroupName))["status"]
        return {"nodegroup": {"status": status, "nodegroupArn": f"arn:nodegroup/{clusterName}/{nodegroupName}"}}

    def create_nodegroup(self, **request):
        self.requests["create_nodegroup"] = request
        self.nodegroups[(request["clusterName"], request["nodegroupName"])] = {"status": "ACTIVE"}

    def delete_nodegroup(self, clusterName, nodegroupName):
        self.calls.append("delete_nodegroup")
        self._delete(self.nodegroups, (clusterName, nodegroupName))

    def create_access_entry(self, **request):
        return {"accessEntry": {"accessEntryArn": "arn:access-entry"}}

    def associate_access_policy(self, **request):
        return {}

    def delete_access_entry(self, clusterName, principalArn):
        if (clusterName, principalArn) not in self.access_entries:
            raise ResourceNotFoundException("access entry not found")
        self.access_entries.remove((clusterName, principalArn))

    def get_waiter(self, name):
        return types.SimpleNamespace(wait=lambda **kwargs: None)


def load_beta(eks, cfnresponse):
    """Import a fresh copy of beta.py with boto3 and cfnresponse replaced by fakes."""
    def client(service, **kwargs):
        if service == "eks":
            return eks
        if service == "cloudformation":
            return types.SimpleNamespace(describe_stacks=lambda StackName: {"Stacks": [{}]})
        raise AssertionError(f"unexpected boto3 client: {service}")

    boto3 = types.SimpleNamespace(client=client)
    with mock.patch.dict(sys.modules, {"boto3": boto3, "cfnresponse": cfnresponse}):
        spec = importlib.util.spec_from_file_location("beta", os.path.join(HERE, "beta.py"))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
    return module


class BetaTestCase(unittest.TestCase):
    def setUp(self):
        self.eks = FakeEKS()
        self.cfn = mock.Mock(SUCCESS="SUCCESS", FAILED="FAILED")
        self.beta = load_beta(self.eks, self.cfn)
        self.sleep = self.patch(mock.patch.object(self.beta.time, "sleep"))
        self.patch(mock.patch.dict(os.environ, {"AWS_ENDPOINT_URL_EKS": "https://eks.example.com"}))

    def patch(self, patcher):
        self.addCleanup(patcher.stop)
        return patcher.start()

    def run_handler(self, request_type, resource_type, context=None, **properties):
        """Run the handler and return the (status, data) it sent to CloudFormation."""
        event = {"RequestType": request_type, "ResourceType": resource_type, "PhysicalResourceId": "id",
                 "StackId": "arn:aws:cloudformation:us-west-2:111122223333:stack/test/guid",
                 "ResponseURL": "https://example.com/response", "ResourceProperties": properties}
        self.beta.handler(event, context or FakeContext())
        self.cfn.send.assert_called_once()
        _, _, status, data = self.cfn.send.call_args.args
        return status, data


class ClusterDeleteTest(BetaTestCase):
    def delete(self, context=None):
        return self.run_handler("Delete", "Custom::EksCluster", context, Name="demo")

    def test_missing_cluster_is_success(self):
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertNotIn("delete_cluster", self.eks.calls)

    def test_active_cluster_is_deleted_and_waited_for(self):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertEqual(self.eks.calls.count("delete_cluster"), 1)
        self.assertEqual(self.eks.calls[-1], "describe_cluster")
        self.assertEqual(self.sleep.call_count, self.eks.delete_polls)

    def test_cluster_already_deleting_is_not_deleted_again(self):
        self.eks.clusters["demo"] = {"status": "DELETING", "polls_left": 3}
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertNotIn("delete_cluster", self.eks.calls)

    def test_cluster_disappearing_before_delete_is_success(self):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        self.patch(mock.patch.object(self.eks, "delete_cluster", side_effect=ResourceNotFoundException()))
        self.assertEqual(self.delete()[0], "SUCCESS")

    def test_timeout_reports_failed_before_lambda_runs_out_of_time(self):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        self.eks.delete_polls = 1000
        context = FakeContext(remaining_millis=120 * 1000, poll_cost_millis=10 * 1000)
        status, data = self.delete(context)
        self.assertEqual(status, "FAILED")
        self.assertIn("Timed out", data["Message"])
        self.assertGreaterEqual(context.remaining_millis, 2 * self.beta.DELETE_POLL_INTERVAL_SECONDS * 1000)

    def test_other_errors_fail(self):
        self.patch(mock.patch.object(self.eks, "describe_cluster", side_effect=Exception("not authorized")))
        self.assertEqual(self.delete(), ("FAILED", {"Message": "not authorized"}))


class NodegroupDeleteTest(BetaTestCase):
    def delete(self):
        return self.run_handler("Delete", "Custom::EksManagedNodeGroup", ClusterName="demo", NodegroupName="ng")

    def add_nodegroup(self, status):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        self.eks.nodegroups[("demo", "ng")] = {"status": status, "polls_left": 2}

    def test_missing_nodegroup_is_success(self):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertNotIn("delete_nodegroup", self.eks.calls)

    def test_missing_cluster_is_success(self):
        self.assertEqual(self.delete()[0], "SUCCESS")

    def test_active_nodegroup_is_deleted_and_waited_for(self):
        # This also checks that there are no IAM calls, because load_beta rejects them.
        self.add_nodegroup("ACTIVE")
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertEqual(self.eks.calls.count("delete_nodegroup"), 1)
        self.assertEqual(self.eks.calls[-1], "describe_nodegroup")

    def test_nodegroup_already_deleting_is_not_deleted_again(self):
        self.add_nodegroup("DELETING")
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertNotIn("delete_nodegroup", self.eks.calls)


class AccessEntryDeleteTest(BetaTestCase):
    def delete(self):
        return self.run_handler("Delete", "Custom::EksAccessEntry", ClusterName="demo", PrincipalArn="arn:role")

    def test_missing_access_entry_is_success(self):
        self.assertEqual(self.delete()[0], "SUCCESS")

    def test_existing_access_entry_is_deleted(self):
        self.eks.access_entries.add(("demo", "arn:role"))
        self.assertEqual(self.delete()[0], "SUCCESS")
        self.assertEqual(self.eks.access_entries, set())


class EventLoggingTest(BetaTestCase):
    def test_logged_event_omits_presigned_response_url(self):
        with self.assertLogs(self.beta.logger) as logs:
            self.run_handler("Delete", "Custom::EksCluster", Name="demo")
        self.assertIn("<redacted>", logs.output[0])
        self.assertNotIn("example.com/response", "\n".join(logs.output))
        self.assertEqual(self.cfn.send.call_args.args[0]["ResponseURL"], "https://example.com/response")


class CreateRequestTest(BetaTestCase):
    """ServiceToken and ServiceTimeout configure CloudFormation, so they must not reach EKS."""
    CFN_PROPERTIES = {"ServiceToken": "arn:function", "ServiceTimeout": "2100"}

    def test_cluster_create_request(self):
        status, _ = self.run_handler("Create", "Custom::EksCluster", Name="demo", RoleArn="arn:role",
                                     ResourcesVpcConfig={}, IAMPrincipalArn="arn:admin",
                                     STSRoleArn="arn:sts", **self.CFN_PROPERTIES)
        self.assertEqual(status, "SUCCESS")
        self.assertEqual(self.eks.requests["create_cluster"],
                         {"name": "demo", "roleArn": "arn:role", "resourcesVpcConfig": {}, "tags": {}})

    def test_nodegroup_create_request(self):
        self.eks.clusters["demo"] = {"status": "ACTIVE"}
        status, _ = self.run_handler("Create", "Custom::EksManagedNodeGroup", ClusterName="demo",
                                     NodegroupName="ng", **self.CFN_PROPERTIES)
        self.assertEqual(status, "SUCCESS")
        self.assertEqual(self.eks.requests["create_nodegroup"],
                         {"clusterName": "demo", "nodegroupName": "ng", "tags": {}})


if __name__ == "__main__":
    unittest.main()
