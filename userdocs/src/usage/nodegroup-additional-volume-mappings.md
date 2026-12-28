# Additional Volume Mappings

As an additional configuration option, when dealing with volume mappings, it's possible to configure extra mappings
when the nodegroup is created.

To do this, set the field `additionalVolumes` as follows:

```yaml
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: dev-cluster
  region: eu-north-1

managedNodeGroups:
  - name: ng-1-workers
    labels: { role: workers }
    instanceType: m5.xlarge
    desiredCapacity: 10
    volumeSize: 80
    additionalVolumes:
      - volumeName: '/tmp/mount-1' # required
        volumeSize: 80
        volumeType: 'gp3'
        volumeEncrypted: true
        volumeKmsKeyID: 'id'
        volumeIOPS: 3000
        volumeThroughput: 125
      - volumeName: '/tmp/mount-2'  # required
        volumeSize: 80
        volumeType: 'gp2'
        snapshotID: 'snapshot-id'
```

## EBS adaptive volumes

`volumeType` also accepts the adaptive volume types `gp3a` and `io2a`, for both the root volume and `additionalVolumes`.

- `gp3a` takes `volumeIOPS` (1000-80000) and `volumeThroughput` (125-2000). If they are unset, eksctl sets 3000 IOPS and 125 MiB/s, the same as for `gp3`.
- `io2a` takes `volumeIOPS` (100-256000) but not `volumeThroughput`. EC2 requires IOPS for `io2a`, so eksctl sets 100 if it is unset.

Adaptive volumes are not available in every region, or on Outposts, Local Zones and Wavelength. See [EBS volume types](https://docs.aws.amazon.com/ebs/latest/userguide/ebs-volume-types.html).

For more details about selecting volumeNames, see the [device naming documentation](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/device_naming.html).
To find out more about EBS volumes, Instance volume limits or Block device mappings visit [this page](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/Storage.html).