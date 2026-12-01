import hashlib
import json
import tempfile
import unittest
from pathlib import Path
import importlib.util

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("cloud_release", ROOT / "hack/worker-appliance/cloud-release.py")
release = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(release)


class CloudReleaseTests(unittest.TestCase):
    def test_plan_embeds_one_verified_archive_without_a_package_lock(self):
        with tempfile.TemporaryDirectory() as directory:
            archive = Path(directory) / "builder.oci"
            archive.write_bytes(b"oci-archive")
            plan = release.ReleasePlan(release.FEDORA_CLOUD_SHA256, archive, "localhost/worker:release")
            body = plan.as_dict()
            self.assertEqual(body["builderArchiveSHA256"], hashlib.sha256(b"oci-archive").hexdigest())
            self.assertFalse(body["packageLock"])
            self.assertFalse(body["containerDisk"])
            self.assertEqual(body["cloudSHA256"], release.FEDORA_CLOUD_SHA256)
            self.assertEqual(body["checksumURL"], release.FEDORA_CLOUD_CHECKSUM_URL)
            self.assertNotEqual(body["cloudSHA256"], release.PLACEHOLDER_CLOUD_SHA256)
            customize = body["commands"][0]
            self.assertEqual(customize[0], "virt-customize")
            self.assertIn("builder.oci:/appliance", customize)
            self.assertIn(release.ENABLE_WORKER, customize)
            self.assertIn(release.MASK_BOOT, customize)
            self.assertIn("cloud-init-local.service", release.MASK_BOOT)
            self.assertIn("serial-getty@ttyS0.service", release.MASK_BOOT)
            self.assertEqual(body["commands"][2][:3], ["podman", "build", "-f"])
            self.assertIn("GUEST_IMAGE=" + release.GUEST_DISK_IMAGE, body["commands"][3])
            self.assertNotIn(".raw", json.dumps(body["commands"]))
            self.assertEqual(body["commands"][4][:3], ["podman", "push", "--digestfile"])
            self.assertNotIn("packages.lock", json.dumps(body))
            with self.assertRaises(ValueError):
                release.ReleasePlan("short", archive, "out")

    def test_placeholder_checksum_does_not_execute(self):
        with tempfile.TemporaryDirectory() as directory:
            archive = Path(directory) / "builder.oci"
            archive.write_bytes(b"oci-archive")
            import sys
            old = sys.argv
            sys.argv = ["cloud-release.py", "--builder-archive", str(archive), "--output", "worker", "--cloud-sha256", release.PLACEHOLDER_CLOUD_SHA256]
            try:
                with self.assertRaises(SystemExit) as raised:
                    release.main()
                self.assertIn("placeholder", str(raised.exception))
            finally:
                sys.argv = old

    def test_plan_flag_writes_without_downloading(self):
        with tempfile.TemporaryDirectory() as directory:
            archive = Path(directory) / "builder.oci"
            plan_path = Path(directory) / "plan.json"
            archive.write_bytes(b"oci-archive")
            import sys
            old = sys.argv
            sys.argv = ["cloud-release.py", "--builder-archive", str(archive), "--output", "worker", "--plan", str(plan_path)]
            try:
                release.main()
            finally:
                sys.argv = old
            body = json.loads(plan_path.read_text())
            self.assertEqual(body["cloudSHA256"], release.FEDORA_CLOUD_SHA256)
            self.assertEqual(body["commands"][0][0], "virt-customize")


if __name__ == "__main__":
    unittest.main()
