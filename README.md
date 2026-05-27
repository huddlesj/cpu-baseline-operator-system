# CPU Baseline Operator

CPU Baseline Operator selects a conservative OpenShift Virtualization CPU model baseline for heterogeneous clusters and can patch the cluster `HyperConverged` resource.

The first target use case is VMware-to-OpenShift Virtualization migration with MTV, where VMs need a CPU model that can migrate across all eligible virtualization nodes.

## Behavior

- Watches `CpuBaselinePolicy` custom resources.
- Lists eligible Kubernetes nodes.
- Reads KubeVirt CPU model labels from nodes.
- Computes the intersection of migration-compatible CPU models.
- Chooses a preferred model from the intersection.
- Patches `HyperConverged.spec.defaultCPUModel` unless `dryRun` is enabled.
- Reports selected model, common models, node counts, and warnings in status.

## CPU Labels

The operator prefers migration-safe labels:

```text
cpu-model-migration.node.kubevirt.io/<model>
```

If `spec.allowNonMigrationLabels` is true, it can fall back to:

```text
cpu-model.node.kubevirt.io/<model>
```

## Example

```yaml
apiVersion: virt.jk308.com/v1alpha1
kind: CpuBaselinePolicy
metadata:
  name: cluster
spec:
  dryRun: true
  hyperConvergedName: kubevirt-hyperconverged
  hyperConvergedNamespace: openshift-cnv
  nodeSelector:
    node-role.kubernetes.io/worker: ""
  preferredModels:
    - Skylake-Client-IBRS
    - Haswell-noTSX-IBRS
    - IvyBridge
  rejectMixedVendors: true
```

## Notes

Changing `defaultCPUModel` affects new or restarted VMs. It does not change already running VMIs. Future versions may add per-VM reporting, feature masking, and restart coordination.

## OLM Packaging

The repository includes a `v0.1.0` OLM bundle in `bundle/` and a simple file-based catalog in `catalog/`.

Build images with Podman:

```bash
make podman-build
make bundle-build
make catalog-build
```

Push images after setting the image variables if needed:

```bash
make podman-push IMAGE=quay.io/jk308/cpu-baseline-operator:v0.1.0
make bundle-push BUNDLE_IMG=quay.io/jk308/cpu-baseline-operator-bundle:v0.1.0
make catalog-push CATALOG_IMG=quay.io/jk308/cpu-baseline-operator-catalog:v0.1.0
```

The bundle can be validated with:

```bash
operator-sdk bundle validate ./bundle
```
