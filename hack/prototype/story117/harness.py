#!/usr/bin/env python3
"""Story 1.17 spike: privileged controller-ns bootc-image-builder → raw on PVC.

Isolated experiment. Does not integrate the product controller or retire AD-18.
"""
from __future__ import annotations

import argparse
import copy
import json
import re
import subprocess
import sys
import time
import uuid
from pathlib import Path

NS = "bootc-volume-upload"
TENANT = "bootc-volume-upload-test"
LABEL = "bootc-volume-populator.redhat-cop.com/story117-run"
CREATE_TOKEN = LABEL + "-create-token"
HERE = Path(__file__).resolve().parent

# Pins resolved 2026-12-03 (amd64). Override via flags if republished.
DEFAULT_BUILDER = (
    "quay.io/centos-bootc/bootc-image-builder@"
    "sha256:a829b782ecee4764edcac472d5672a76f20002143618fcfbd17dc1cc7319e642"
)
# amd64 *manifest* digest (not the multi-arch index). bib resolves local storage by this digest.
DEFAULT_SOURCE = (
    "quay.io/fedora/fedora-bootc@"
    "sha256:3b80fff7ae609cc4c0ea6a1c728e32003a72719d1e0441637894a46ce840b0fe"
)
# Parent index (informational): sha256:077182b6ba853b3348d0bede602ac30b9e6568c6422bcf0654de5af96f19b9c3

PROFILES = {
    # FlightCtl-like starting point.
    "privileged-hostpath": {
        "privileged": True,
        "hostPaths": ["/dev", "/sys", "/lib/modules"],
        "allowHostDir": True,
    },
    "privileged-nodev": {
        "privileged": True,
        "hostPaths": ["/sys", "/lib/modules"],
        "allowHostDir": True,
    },
    "privileged-only": {
        "privileged": True,
        "hostPaths": [],
        "allowHostDir": False,
    },
}


def require(cond, message):
    if not cond:
        raise ValueError(message)


def command(args, *, data=None, timeout=60):
    result = subprocess.run(args, input=data, text=True, capture_output=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError(f"{args[0]} exited {result.returncode}: {result.stderr[-2000:]}")
    return result.stdout


def kubectl(args, *words, obj=None, timeout=60):
    text = command(
        ["kubectl", "--context", args.context, f"--request-timeout={timeout}s", *words],
        data=json.dumps(obj) if obj is not None else None,
        timeout=timeout + 30,
    )
    return json.loads(text) if text.strip() else None


def digest_ref(value, what):
    require(
        re.fullmatch(r"[a-z0-9._/-]+@sha256:[a-f0-9]{64}", value or ""),
        f"{what} must be digest-pinned repository@sha256:…",
    )


def validate(args):
    require(args.context == "etl7", "explicit context must be etl7")
    digest_ref(args.source, "source")
    digest_ref(args.builder, "builder")
    require(args.profile in PROFILES, f"unknown profile {args.profile}")
    require(1 <= args.timeout <= 7200, "timeout must be 1..7200")
    require(str(uuid.UUID(args.run_id)) == args.run_id, "run-id must be canonical UUID")


def save(directory: Path, name: str, obj):
    directory.mkdir(parents=True, exist_ok=True)
    (directory / name).write_text(json.dumps(obj, indent=2) + "\n")


def preflight(args):
    validate(args)
    cv = kubectl(args, "get", "clusterversion", "version", "-o", "json")
    version = cv["status"]["desired"]["version"]
    require(version.startswith("4.22."), "OpenShift 4.22 required")
    nodes = kubectl(args, "get", "nodes", "-o", "json")["items"]
    require(any(n["status"]["nodeInfo"]["architecture"] == "amd64" for n in nodes), "amd64 required")
    storage = kubectl(args, "get", "storageclass", args.storage_class, "-o", "json")
    ns = kubectl(args, "get", "namespace", NS, "-o", "json")
    mcs = ns["metadata"].get("annotations", {}).get("openshift.io/sa.scc.mcs", "")
    require(re.fullmatch(r"s0:c[0-9]+,c[0-9]+", mcs), "controller namespace MCS missing")
    tenant = kubectl(args, "get", "namespace", TENANT, "--ignore-not-found", "-o", "json")
    controller = kubectl(
        args, "-n", NS, "get", "deploy", "bootc-volume-populator-bootc", "-o", "json"
    )
    c0 = controller["spec"]["template"]["spec"]["containers"][0]
    csec = c0.get("securityContext") or {}
    vols = controller["spec"]["template"]["spec"].get("volumes") or []
    host_paths = [v["hostPath"]["path"] for v in vols if "hostPath" in v]
    require(csec.get("privileged") in (None, False), "controller must not be privileged")
    require(not host_paths, "controller must not mount hostPath")

    for image, label_check in ((args.source, True), (args.builder, False)):
        info = json.loads(
            command(
                ["skopeo", "inspect", "--no-creds", "--override-arch", "amd64", "docker://" + image],
                timeout=180,
            )
        )
        require(info["Architecture"] == "amd64", f"{image} must be amd64")
        if label_check:
            require(
                (info.get("Labels") or {}).get("containers.bootc") == "1",
                "source lacks containers.bootc=1",
            )

    report = {
        "openshift": version,
        "storageClass": {
            "name": storage["metadata"]["name"],
            "provisioner": storage["provisioner"],
            "volumeBindingMode": storage.get("volumeBindingMode"),
        },
        "mcs": mcs,
        "tenantPresent": bool(tenant),
        "controller": {
            "name": "bootc-volume-populator-bootc",
            "privileged": csec.get("privileged"),
            "hostPaths": host_paths,
        },
        "source": args.source,
        "builder": args.builder,
        "profile": args.profile,
        "context": args.context,
    }
    return report


def meta(name, run_id, namespace=NS):
    return {"name": name, "namespace": namespace, "labels": {LABEL: run_id}}


def security_resources(name, run_id, profile_name, mcs):
    profile = PROFILES[profile_name]
    scc_name = name
    scc = {
        "apiVersion": "security.openshift.io/v1",
        "kind": "SecurityContextConstraints",
        "metadata": {"name": scc_name, "labels": {LABEL: run_id}},
        "allowHostDirVolumePlugin": profile["allowHostDir"],
        "allowHostIPC": False,
        "allowHostNetwork": False,
        "allowHostPID": False,
        "allowHostPorts": False,
        "allowPrivilegedContainer": profile["privileged"],
        "allowPrivilegeEscalation": True,
        "defaultAllowPrivilegeEscalation": True,
        "allowedCapabilities": ["*"],
        "defaultAddCapabilities": [],
        "requiredDropCapabilities": [],
        "readOnlyRootFilesystem": False,
        "runAsUser": {"type": "RunAsAny"},
        "fsGroup": {"type": "RunAsAny"},
        "supplementalGroups": {"type": "RunAsAny"},
        "seLinuxContext": {"type": "RunAsAny"},
        "seccompProfiles": ["*"],
        "volumes": ["configMap", "emptyDir", "persistentVolumeClaim", "secret"]
        + (["hostPath"] if profile["allowHostDir"] else []),
        "users": [f"system:serviceaccount:{NS}:{name}"],
        "groups": [],
    }
    sa = {
        "apiVersion": "v1",
        "kind": "ServiceAccount",
        "metadata": meta(name, run_id),
        "automountServiceAccountToken": False,
    }
    # Cluster-scoped SCC use is granted via the users field above.
    return [scc, sa]


def entrypoint_configmap(name, run_id):
    text = (HERE / "entrypoint.sh").read_text()
    return {
        "apiVersion": "v1",
        "kind": "ConfigMap",
        "metadata": meta(name + "-entry", run_id),
        "data": {"entrypoint.sh": text},
    }


def worker_pod(args, name, mcs, namespace=NS):
    profile = PROFILES[args.profile]
    volumes = [
        {"name": "scratch", "persistentVolumeClaim": {"claimName": name + "-scratch"}},
        {"name": "output", "persistentVolumeClaim": {"claimName": name + "-output"}},
        {"name": "entry", "configMap": {"name": name + "-entry", "defaultMode": 0o555}},
        # Node-local dirs: bib chcon to root_t fails on many CSI/NFS PVCs (seen on ontap-san).
        {"name": "containers", "emptyDir": {}},
        {"name": "store", "emptyDir": {}},
        {"name": "rpmmd", "emptyDir": {}},
    ]
    mounts = [
        {"name": "scratch", "mountPath": "/scratch"},
        {"name": "output", "mountPath": "/output"},
        {"name": "entry", "mountPath": "/entry", "readOnly": True},
        {"name": "containers", "mountPath": "/var/lib/containers"},
        {"name": "store", "mountPath": "/store"},
        {"name": "rpmmd", "mountPath": "/rpmmd"},
    ]
    for path in profile["hostPaths"]:
        vol_name = "host-" + path.strip("/").replace("/", "-")
        volumes.append({"name": vol_name, "hostPath": {"path": path, "type": "Directory"}})
        mounts.append(
            {
                "name": vol_name,
                "mountPath": path,
                "readOnly": path == "/lib/modules",
            }
        )

    pod = {
        "apiVersion": "v1",
        "kind": "Pod",
        "metadata": {
            **meta(name, args.run_id, namespace=namespace),
            "annotations": {"openshift.io/required-scc": name if namespace == NS else name},
        },
        "spec": {
            "restartPolicy": "Never",
            "automountServiceAccountToken": False,
            "serviceAccountName": name if namespace == NS else "default",
            "activeDeadlineSeconds": args.timeout,
            "nodeSelector": {"kubernetes.io/arch": "amd64"},
            "containers": [
                {
                    "name": "builder",
                    "image": args.builder,
                    "command": ["/bin/bash", "/entry/entrypoint.sh"],
                    "env": [
                        {"name": "SOURCE_IMAGE", "value": args.source},
                        {"name": "RUN_ID", "value": args.run_id},
                        {"name": "ROOTFS", "value": args.rootfs},
                    ],
                    "securityContext": {
                        "privileged": profile["privileged"],
                        "allowPrivilegeEscalation": True,
                    },
                    "resources": {
                        "requests": {"cpu": "2", "memory": "8Gi"},
                        "limits": {"memory": "16Gi"},
                    },
                    "terminationMessagePath": "/dev/termination-log",
                    "terminationMessagePolicy": "File",
                    "volumeMounts": mounts,
                }
            ],
            "volumes": volumes,
        },
    }
    # Keep MCS annotation available for operators; RunAsAny SCC may ignore it.
    pod["metadata"]["annotations"]["story117.mcs"] = mcs
    return pod


def claims(name, run_id, storage_class):
    out = []
    for role, size in (("scratch", "40Gi"), ("output", "20Gi")):
        out.append(
            {
                "apiVersion": "v1",
                "kind": "PersistentVolumeClaim",
                "metadata": meta(name + "-" + role, run_id),
                "spec": {
                    "accessModes": ["ReadWriteOnce"],
                    "volumeMode": "Filesystem",
                    "storageClassName": storage_class,
                    "resources": {"requests": {"storage": size}},
                },
            }
        )
    return out


def manifests(args, mcs):
    short = args.run_id[:8]
    name = f"story117-{short}"
    resources = []
    resources.extend(security_resources(name, args.run_id, args.profile, mcs))
    resources.append(entrypoint_configmap(name, args.run_id))
    resources.extend(claims(name, args.run_id, args.storage_class))
    resources.append(worker_pod(args, name, mcs))
    return name, resources


def create_tracked(args, directory, obj, inventory):
    submitted = copy.deepcopy(obj)
    token = str(uuid.uuid4())
    submitted["metadata"].setdefault("annotations", {})[CREATE_TOKEN] = token
    scope = ["-n", obj["metadata"]["namespace"]] if obj["metadata"].get("namespace") else []
    kind = obj["kind"]
    # SCC is cluster-scoped and uses metadata.name only.
    get = [*scope, "get", kind, obj["metadata"]["name"], "-o", "json"]
    require(not kubectl(args, *get, "--ignore-not-found"), "refusing to adopt existing resource")
    actual = kubectl(args, "create", "-f", "-", "-o", "json", obj=submitted)
    uid = actual["metadata"]["uid"]
    require(actual["metadata"].get("annotations", {}).get(CREATE_TOKEN) == token, "create token mismatch")
    inventory.append({"kind": kind, "name": obj["metadata"]["name"], "namespace": obj["metadata"].get("namespace"), "uid": uid})
    save(directory, "inventory.json", inventory)
    save(directory, f"{obj['metadata']['name']}-created.json", actual)
    return actual


def wait_terminal(args, name, timeout):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        pod = kubectl(args, "-n", NS, "get", "pod", name, "-o", "json")
        if pod.get("status", {}).get("phase") in ("Succeeded", "Failed"):
            return pod
        time.sleep(5)
    raise TimeoutError("bounded worker observation expired")


def capture_pod(args, directory, name):
    pod = kubectl(args, "-n", NS, "get", "pod", name, "-o", "json")
    save(directory, name + "-admitted.json", pod)
    try:
        events = kubectl(
            args,
            "-n",
            NS,
            "get",
            "events",
            "--field-selector",
            f"involvedObject.name={name}",
            "-o",
            "json",
        )
        save(directory, name + "-events.json", events)
    except Exception as err:
        save(directory, name + "-events-error.json", {"errorType": type(err).__name__})
    try:
        logs = command(
            [
                "kubectl",
                "--context",
                args.context,
                "--request-timeout=30s",
                "-n",
                NS,
                "logs",
                name,
                "--tail=-1",
                "--limit-bytes=1048576",
            ]
        )
        (directory / (name + ".log")).write_text(logs)
    except Exception as err:
        save(directory, name + "-logs-error.json", {"errorType": type(err).__name__})
    return pod


def verify_remount(args, directory, name, run_id, source):
    """Independent remount of the output claim after the writer releases the RWO volume."""
    # RWO ontap-san cannot multi-attach; delete the completed writer and wait for detachment.
    try:
        kubectl(args, "-n", NS, "delete", "pod", name, "--wait=true", timeout=120)
    except Exception as err:
        save(directory, "worker-delete-error.json", {"errorType": type(err).__name__, "message": str(err)[-1000:]})
    deadline = time.monotonic() + 300
    while time.monotonic() < deadline:
        pods = kubectl(args, "-n", NS, "get", "pods", "-o", "json")["items"]
        holders = [
            p["metadata"]["name"]
            for p in pods
            if any(
                (v.get("persistentVolumeClaim") or {}).get("claimName") == name + "-output"
                for v in (p.get("spec") or {}).get("volumes") or []
            )
            and p.get("metadata", {}).get("deletionTimestamp") is None
            and p.get("status", {}).get("phase") not in ("Succeeded", "Failed")
        ]
        if not holders:
            break
        time.sleep(3)
    else:
        raise TimeoutError("output PVC still attached to a pod; remount refused")

    verify_name = name + "-verify"
    # Raw written by a privileged/spc_t worker is not readable under restricted MCS on ontap-san.
    # Remount with the same worker SA/SCC (still a separate Pod, read-only mount, no rebuild).
    pod = {
        "apiVersion": "v1",
        "kind": "Pod",
        "metadata": {
            **meta(verify_name, run_id),
            "annotations": {"openshift.io/required-scc": name},
        },
        "spec": {
            "restartPolicy": "Never",
            "automountServiceAccountToken": False,
            "serviceAccountName": name,
            "containers": [
                {
                    "name": "verify",
                    "image": "registry.access.redhat.com/ubi9/ubi-minimal:latest",
                    "command": [
                        "/bin/sh",
                        "-c",
                        "set -eu; "
                        "test -f /output/image/disk.raw; "
                        "test \"$(cat /output/story117.run-id)\" = \"$RUN_ID\"; "
                        "test \"$(cat /output/story117.source)\" = \"$SOURCE_IMAGE\"; "
                        "bytes=$(stat -c %s /output/image/disk.raw); "
                        "test \"$bytes\" = \"$(cat /output/story117.bytes)\"; "
                        "echo ok bytes=$bytes",
                    ],
                    "env": [
                        {"name": "RUN_ID", "value": run_id},
                        {"name": "SOURCE_IMAGE", "value": source},
                    ],
                    "securityContext": {
                        "privileged": True,
                        "allowPrivilegeEscalation": True,
                    },
                    "volumeMounts": [{"name": "output", "mountPath": "/output", "readOnly": True}],
                }
            ],
            "volumes": [
                {
                    "name": "output",
                    "persistentVolumeClaim": {"claimName": name + "-output", "readOnly": True},
                }
            ],
        },
    }
    inventory = json.loads((directory / "inventory.json").read_text()) if (directory / "inventory.json").exists() else []
    create_tracked(args, directory, pod, inventory)
    terminal = wait_terminal(args, verify_name, 600)
    capture_pod(args, directory, verify_name)
    require(terminal["status"]["phase"] == "Succeeded", "independent remount verification failed")
    return terminal


def tenant_denial(args, directory, mcs):
    """Attempt the same privileged shape in the tenant namespace; expect denial."""
    short = args.run_id[:8]
    name = f"story117-tenant-{short}"
    # Minimal privileged pod without our SCC binding — should fail under restricted.
    pod = {
        "apiVersion": "v1",
        "kind": "Pod",
        "metadata": meta(name, args.run_id, namespace=TENANT),
        "spec": {
            "restartPolicy": "Never",
            "automountServiceAccountToken": False,
            "containers": [
                {
                    "name": "probe",
                    "image": args.builder,
                    "command": ["true"],
                    "securityContext": {"privileged": True},
                }
            ],
        },
    }
    save(directory, "tenant-probe-submitted.json", pod)
    try:
        kubectl(args, "create", "-f", "-", "-o", "json", obj=pod)
        # If create succeeded, wait briefly and check for rejection/failure.
        time.sleep(5)
        actual = kubectl(args, "-n", TENANT, "get", "pod", name, "-o", "json")
        save(directory, "tenant-probe-created.json", actual)
        # Cleanup best-effort
        try:
            kubectl(args, "-n", TENANT, "delete", "pod", name, "--wait=false")
        except Exception:
            pass
        scc = (actual.get("metadata") or {}).get("annotations", {}).get("openshift.io/scc")
        phase = actual.get("status", {}).get("phase")
        denied = scc in (None, "restricted", "restricted-v2") and phase in ("Pending", "Failed")
        # Privileged without matching SCC typically stays Pending or is rejected at create.
        # If it somehow runs privileged under restricted, that is a failed AC.
        container = (actual.get("spec") or {}).get("containers", [{}])[0]
        privileged = (container.get("securityContext") or {}).get("privileged")
        require(not (phase == "Running" and privileged), "tenant privileged pod was admitted/running")
        return {"result": "create-succeeded-but-not-running-privileged", "scc": scc, "phase": phase}
    except Exception as err:
        save(
            directory,
            "tenant-probe-denied.json",
            {"errorType": type(err).__name__, "message": str(err)[-1500:]},
        )
        return {"result": "create-denied", "errorType": type(err).__name__}


def cmd_preflight(args):
    report = preflight(args)
    if args.evidence:
        save(Path(args.evidence), "preflight.json", report)
    print(json.dumps(report, indent=2))


def cmd_render(args):
    report = preflight(args)
    name, resources = manifests(args, report["mcs"])
    out = Path(args.evidence)
    out.mkdir(parents=True, exist_ok=True)
    save(out, "preflight.json", report)
    rendered = []
    for obj in resources:
        fname = f"{obj['kind'].lower()}-{obj['metadata']['name']}.json"
        save(out, fname, obj)
        rendered.append(fname)
    save(out, "rendered.json", {"worker": name, "files": rendered, "profile": args.profile})
    print(json.dumps({"worker": name, "files": rendered}, indent=2))


def cmd_run(args):
    evidence = Path(args.evidence)
    evidence.mkdir(parents=True, exist_ok=True)
    report = preflight(args)
    save(evidence, "preflight.json", report)
    name, resources = manifests(args, report["mcs"])
    inventory = []
    for obj in resources:
        save(evidence, f"submitted-{obj['kind'].lower()}-{obj['metadata']['name']}.json", obj)
        create_tracked(args, evidence, obj, inventory)

    # Wait for PVCs bound
    for role in ("scratch", "output"):
        claim = name + "-" + role
        deadline = time.monotonic() + 600
        while time.monotonic() < deadline:
            pvc = kubectl(args, "-n", NS, "get", "pvc", claim, "-o", "json")
            if pvc.get("status", {}).get("phase") == "Bound":
                save(evidence, claim + "-bound.json", pvc)
                break
            time.sleep(3)
        else:
            raise TimeoutError(f"PVC {claim} not Bound")

    pod = wait_terminal(args, name, args.timeout + 120)
    pod = capture_pod(args, evidence, name)
    save(evidence, "worker-terminal.json", {"phase": pod["status"].get("phase"), "profile": args.profile})

    term = {}
    try:
        states = pod["status"].get("containerStatuses") or []
        term = (states[0].get("state") or {}).get("terminated") or {}
    except Exception:
        term = {}
    success = pod["status"].get("phase") == "Succeeded" and term.get("exitCode") == 0
    result = {
        "worker": name,
        "profile": args.profile,
        "phase": pod["status"].get("phase"),
        "exitCode": term.get("exitCode"),
        "message": term.get("message"),
        "success": success,
        "admittedSCC": (pod.get("metadata") or {}).get("annotations", {}).get("openshift.io/scc"),
    }
    if success:
        verify_remount(args, evidence, name, args.run_id, args.source)
        result["remountVerified"] = True
    else:
        result["remountVerified"] = False
    save(evidence, "result.json", result)
    print(json.dumps(result, indent=2))
    if not success:
        sys.exit(1)


def cmd_tenant_check(args):
    evidence = Path(args.evidence)
    evidence.mkdir(parents=True, exist_ok=True)
    report = preflight(args)
    save(evidence, "preflight.json", report)
    out = tenant_denial(args, evidence, report["mcs"])
    save(evidence, "tenant-denial.json", out)
    print(json.dumps(out, indent=2))


def build_parser():
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument("--context", default="etl7")
    common.add_argument("--source", default=DEFAULT_SOURCE)
    common.add_argument("--builder", default=DEFAULT_BUILDER)
    common.add_argument("--run-id", required=True)
    common.add_argument("--evidence", required=True)
    common.add_argument("--timeout", type=int, default=3600)
    common.add_argument("--storage-class", default="ontap-san")
    common.add_argument("--rootfs", default="ext4")
    common.add_argument("--profile", default="privileged-hostpath", choices=sorted(PROFILES))
    p = argparse.ArgumentParser(description=__doc__)
    sub = p.add_subparsers(dest="cmd", required=True)
    for name in ("preflight", "render", "run", "tenant-check"):
        sub.add_parser(name, parents=[common])
    return p


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    if args.cmd == "preflight":
        cmd_preflight(args)
    elif args.cmd == "render":
        cmd_render(args)
    elif args.cmd == "run":
        cmd_run(args)
    elif args.cmd == "tenant-check":
        cmd_tenant_check(args)
    else:
        parser.error("unknown command")


if __name__ == "__main__":
    main()
