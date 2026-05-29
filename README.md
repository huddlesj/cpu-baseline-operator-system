# CPU Baseline Operator

CPU Baseline Operator selects a conservative OpenShift Virtualization CPU model baseline for heterogeneous clusters and can patch the cluster `HyperConverged` resource.

The first target use case is VMware-to-OpenShift Virtualization migration with MTV, where VMs need a CPU model that can migrate across all eligible virtualization nodes.

## Behavior

- Watches `CpuBaselinePolicy` custom resources.
- Lists eligible Kubernetes nodes.
- Reads KubeVirt CPU model labels from nodes.
- Computes the intersection of migration-compatible CPU models.
- Chooses a model from the intersection using an explicit selection strategy.
- Reports selected model, common models, per-node model data, drift, node counts, and warnings in status.
- Patches `HyperConverged.spec.defaultCPUModel` only when `spec.apply: true` and `spec.dryRun: false`.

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
apiVersion: virt.redhat.com/v1alpha1
kind: CpuBaselinePolicy
metadata:
  name: cluster
spec:
  apply: false
  dryRun: true
  hyperConvergedName: kubevirt-hyperconverged
  hyperConvergedNamespace: openshift-cnv
  nodeSelector:
    node-role.kubernetes.io/worker: ""
  preferredModels:
    - Skylake-Client-IBRS
    - Haswell-noTSX-IBRS
    - IvyBridge
  selectionStrategy: PreferredOrder
  rejectMixedVendors: true
```

## Selection Strategies

`spec.selectionStrategy` controls how the operator chooses from the common CPU model intersection:

- `PreferredOrder`: choose the first common model listed in `spec.preferredModels`; if none match, choose the most capable known common model.
- `MostCapableCommon`: choose the most capable known model in the common intersection.
- `OldestCommon`: choose the oldest known model in the common intersection.
- `ManualOnly`: require `spec.preferredModels` to contain a common model.

The default strategy is `PreferredOrder`.

## Notes

Changing `defaultCPUModel` affects new or restarted VMs. It does not change already running VMIs. Future versions may add per-VM reporting, feature masking, and restart coordination.

## Developer Smoke Test

Use this path to test the controller from a workstation before publishing an operator image. It installs only the CRD in the cluster and runs the controller locally with your active kubeconfig.

Install the CRD:

```bash
kubectl apply -f config/crd/bases/virt.redhat.com_cpubaselinepolicies.yaml
```

Run the controller locally:

```bash
go run ./cmd/manager --metrics-bind-address=0
```

In another terminal, apply the sample policy:

```bash
kubectl apply -f config/samples/virt_v1alpha1_cpubaselinepolicy.yaml
```

Inspect the result:

```bash
kubectl get cpubaselinepolicy cluster -o yaml
```

The sample starts with `dryRun: true` and `apply: false`, so it reports the selected model and per-node CPU data without patching `HyperConverged`.

To test the actual patch path in a rebuildable lab:

```bash
kubectl patch cpubaselinepolicy cluster --type merge -p '{"spec":{"apply":true,"dryRun":false}}'
kubectl get hyperconverged -n openshift-cnv kubevirt-hyperconverged -o jsonpath='{.spec.defaultCPUModel}'
```

## OLM Packaging

The repository includes a `v0.1.0` OLM bundle in `bundle/` and a simple file-based catalog in `catalog/`.

Build images with Podman. Override the registry values for your environment:

```bash
make podman-build IMAGE=quay.io/redhat/cpu-baseline-operator:v0.1.0
make bundle-build BUNDLE_IMG=quay.io/redhat/cpu-baseline-operator-bundle:v0.1.0
make catalog-build CATALOG_IMG=quay.io/redhat/cpu-baseline-operator-catalog:v0.1.0
```

Push the images:

```bash
make podman-push IMAGE=quay.io/redhat/cpu-baseline-operator:v0.1.0
make bundle-push BUNDLE_IMG=quay.io/redhat/cpu-baseline-operator-bundle:v0.1.0
make catalog-push CATALOG_IMG=quay.io/redhat/cpu-baseline-operator-catalog:v0.1.0
```

The bundle can be validated with:

```bash
operator-sdk bundle validate ./bundle
```

Or without installing `operator-sdk` locally:

```bash
podman run --rm -v "$PWD:/workspace:Z" -w /workspace quay.io/operator-framework/operator-sdk:v1.39.2 bundle validate ./bundle
```

Validate the file-based catalog:

```bash
podman run --rm -v "$PWD/catalog:/configs:Z" quay.io/operator-framework/opm:latest validate /configs
```

## Install With OLM

After pushing the catalog image, create a `CatalogSource`:

```yaml
apiVersion: operators.coreos.com/v1alpha1
kind: CatalogSource
metadata:
  name: cpu-baseline-operator-catalog
  namespace: openshift-marketplace
spec:
  sourceType: grpc
  image: quay.io/redhat/cpu-baseline-operator-catalog:v0.1.0
  displayName: CPU Baseline Operator
  publisher: redhat.com
```

Create an operator namespace:

```bash
kubectl create namespace cpu-baseline-operator-system
```

Create an `OperatorGroup`:

```yaml
apiVersion: operators.coreos.com/v1
kind: OperatorGroup
metadata:
  name: cpu-baseline-operator
  namespace: cpu-baseline-operator-system
spec:
  targetNamespaces:
    - cpu-baseline-operator-system
```

Create a `Subscription`:

```yaml
apiVersion: operators.coreos.com/v1alpha1
kind: Subscription
metadata:
  name: cpu-baseline-operator
  namespace: cpu-baseline-operator-system
spec:
  channel: alpha
  name: cpu-baseline-operator
  source: cpu-baseline-operator-catalog
  sourceNamespace: openshift-marketplace
```

Wait for the install to complete:

```bash
kubectl get csv -n cpu-baseline-operator-system
kubectl get pods -n cpu-baseline-operator-system
```

Apply a policy in dry-run mode first:

```bash
kubectl apply -f config/samples/virt_v1alpha1_cpubaselinepolicy.yaml
kubectl get cpubaselinepolicy cluster -o yaml
```

If the selected model is correct, enable patching:

```bash
kubectl patch cpubaselinepolicy cluster --type merge -p '{"spec":{"apply":true,"dryRun":false}}'
kubectl get hyperconverged -n openshift-cnv kubevirt-hyperconverged -o jsonpath='{.spec.defaultCPUModel}'
```

To return to report-only mode:

```bash
kubectl patch cpubaselinepolicy cluster --type merge -p '{"spec":{"apply":false,"dryRun":true}}'
```
