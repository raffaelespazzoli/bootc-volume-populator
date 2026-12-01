#!/usr/bin/env python3
"""Sole maintainer release entry for the Pod-hosted QEMU worker image.

Customize one digest-pinned official Fedora Cloud disk with virt-customize,
embed the digest-verified image-builder OCI archive, and publish one outer
image that already contains QEMU, the launcher and that guest disk.
There is no package lock, containerDisk, packager or composer publication.
"""
import argparse
import hashlib
import json
import shutil
import subprocess
import urllib.request
from pathlib import Path

# Fedora 45 Cloud Base Generic x86_64, the current published release on 2026-11-26.
# SHA256 is the Generic qcow2 line from Fedora-Cloud-45-1.4-x86_64-CHECKSUM.
# The published worker image digest remains the appliance reproducibility pin.
# Do not add an RPM lock file.
FEDORA_CLOUD_URL = "https://download.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2"
FEDORA_CLOUD_CHECKSUM_URL = "https://download.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-45-1.4-x86_64-CHECKSUM"
FEDORA_CLOUD_SHA256 = "50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0"
PLACEHOLDER_CLOUD_SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
EMBEDDED_BUILDER_REF = "localhost/image-builder:embedded"
GUEST_DISK_IMAGE = "localhost/bootc-appliance-guest:disk"
PACKAGES = ("qemu-kvm", "virtiofsd", "podman", "guestfs-tools", "xfsprogs")
ENABLE_WORKER = "systemctl enable appliance-worker.service"
MASK_BOOT = "systemctl mask cloud-init-local.service cloud-init-main.service cloud-config.service cloud-final.service serial-getty@ttyS0.service"


class ReleasePlan:
    def __init__(self, cloud_sha256, builder_archive, output):
        if len(cloud_sha256) != 64 or any(c not in "0123456789abcdef" for c in cloud_sha256):
            raise ValueError("Fedora Cloud image must be pinned by sha256")
        archive = Path(builder_archive)
        if not archive.is_file():
            raise ValueError("builder OCI archive is required")
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        self.cloud_url = FEDORA_CLOUD_URL
        self.cloud_sha256 = cloud_sha256
        self.builder_archive = str(archive)
        self.builder_archive_sha256 = digest
        self.packages = PACKAGES
        self.output = output
        self.commands = [
            ["virt-customize", "-a", "disk.qcow2", "--install", ",".join(PACKAGES),
             "--mkdir", "/appliance",
             "--copy-in", "appliance-worker:/usr/local/bin",
             "--copy-in", "builder.oci:/appliance",
             "--copy-in", "appliance-worker.service:/etc/systemd/system",
             "--run-command", ENABLE_WORKER,
             "--run-command", MASK_BOOT],
            ["qemu-img", "convert", "-O", "raw", "disk.qcow2", "guest/disk.img"],
            ["podman", "build", "-f", "guest/Containerfile", "-t", GUEST_DISK_IMAGE, "guest"],
            ["podman", "build", "-f", "build/appliance/Containerfile",
             "--build-arg", f"GUEST_IMAGE={GUEST_DISK_IMAGE}", "-t", output, "."],
            ["podman", "push", "--digestfile", "image-digest.txt", output],
        ]

    def as_dict(self):
        return {
            "cloudURL": self.cloud_url,
            "cloudSHA256": self.cloud_sha256,
            "checksumURL": FEDORA_CLOUD_CHECKSUM_URL,
            "builderArchiveSHA256": self.builder_archive_sha256,
            "embeddedBuilder": EMBEDDED_BUILDER_REF,
            "packages": list(self.packages),
            "packageLock": False,
            "containerDisk": False,
            "output": self.output,
            "commands": self.commands,
        }


def download_cloud(url: str, expected: str, destination: Path):
    destination.parent.mkdir(parents=True, exist_ok=True)
    with urllib.request.urlopen(url, timeout=600) as response, destination.open("wb") as out:
        shutil.copyfileobj(response, out)
    digest = hashlib.sha256(destination.read_bytes()).hexdigest()
    if digest != expected:
        destination.unlink(missing_ok=True)
        raise SystemExit(f"Fedora Cloud checksum mismatch: got {digest}")


def execute(plan: ReleasePlan, workdir: Path):
    root = Path.cwd()
    # Historical bootc packages.lock may still exist for prototype evidence; this
    # Cloud path never reads or regenerates it (packageLock remains false).
    disk = workdir / "disk.qcow2"
    download_cloud(plan.cloud_url, plan.cloud_sha256, disk)
    archive = Path(plan.builder_archive).resolve()
    # Stage inputs next to the disk so virt-customize --copy-in paths stay relative.
    for name in ("appliance-worker", "appliance-worker.service"):
        src = root / "bin" / name if name == "appliance-worker" else root / "build/appliance" / name
        if not src.is_file():
            src = root / name
        if not src.is_file():
            raise SystemExit(f"missing release input {name}")
        shutil.copy2(src, workdir / name)
    shutil.copy2(archive, workdir / "builder.oci")
    customize = [
        "virt-customize", "-a", str(disk),
        "--install", ",".join(plan.packages),
        "--mkdir", "/appliance",
        "--copy-in", f"{workdir / 'appliance-worker'}:/usr/local/bin",
        "--copy-in", f"{workdir / 'builder.oci'}:/appliance",
        "--copy-in", f"{workdir / 'appliance-worker.service'}:/etc/systemd/system",
        "--run-command", ENABLE_WORKER,
        "--run-command", MASK_BOOT,
    ]
    subprocess.run(customize, check=True)
    guest = workdir / "guest"
    guest.mkdir(parents=True, exist_ok=True)
    subprocess.run(["qemu-img", "convert", "-O", "raw", str(disk), str(guest / "disk.img")], check=True)
    (guest / "Containerfile").write_text("FROM scratch\nCOPY disk.img /disk/disk.img\n")
    subprocess.run(["podman", "build", "-f", str(guest / "Containerfile"), "-t", GUEST_DISK_IMAGE, str(guest)], check=True)
    subprocess.run(
        ["podman", "build", "-f", str(root / "build/appliance/Containerfile"),
         "--build-arg", f"GUEST_IMAGE={GUEST_DISK_IMAGE}", "-t", plan.output, str(root)],
        check=True,
    )
    subprocess.run(["podman", "push", "--digestfile", str(workdir / "image-digest.txt"), plan.output], check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cloud-sha256", default=FEDORA_CLOUD_SHA256)
    parser.add_argument("--builder-archive", type=Path, required=True)
    parser.add_argument("--output", required=True)
    parser.add_argument("--plan", type=Path, help="write the release plan and do not execute virt-customize")
    parser.add_argument("--workdir", type=Path, default=Path("bin/cloud-release"))
    args = parser.parse_args()
    if args.cloud_sha256 == PLACEHOLDER_CLOUD_SHA256:
        raise SystemExit("replace the placeholder Fedora Cloud checksum with the official published digest before executing the release")
    plan = ReleasePlan(args.cloud_sha256, args.builder_archive, args.output)
    if args.plan:
        args.plan.write_text(json.dumps(plan.as_dict(), indent=2) + "\n")
        return
    execute(plan, args.workdir)


if __name__ == "__main__":
    main()
