"""Local fixture checks: no registry, SDK, daemon or release credentials."""

import copy
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import release_candidate as rc

TESTED = "1" * 40
HEAD = "2" * 40
REFS = {name: "sha256:" + str(i) * 64 for i, name in enumerate(rc.APP, 1)}
PIN = "example.invalid:5000/demo/dependency:v1@sha256:" + "a" * 64
SUBNET = "10.67.85.0/24"


class InvocationTests(unittest.TestCase):
    def test_git_identity_is_bound_to_checkout(self):
        overrides = {"GIT_DIR": "elsewhere", "GIT_WORK_TREE": "other", "GIT_INDEX_FILE": "other-index"}
        with patch.dict(os.environ, overrides), patch.object(subprocess, "run") as command:
            rc.run("git", "rev-parse", "HEAD")
            env = command.call_args.kwargs["env"]
            self.assertTrue(overrides.keys().isdisjoint(env))
            self.assertEqual(env["GIT_NO_REPLACE_OBJECTS"], "1")
            self.assertEqual(env["GIT_NO_LAZY_FETCH"], "1")
            self.assertEqual(command.call_args.kwargs["cwd"], rc.ROOT)


class CandidateTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.apk = Path(work.name) / "DEMO.apk"
        self.apk.write_bytes(b"DEMO, not a signed APK")
        self.config = {"services": {
            key: {"image": PIN, "ports": ["80:80"], "build": {}, "environment": {}, "volumes": [],
                  **({"network_mode": "none"} if key == "auth-keys" else {"networks": {"default": None}})}
            for key in rc.SERVICES
        }}
        for key, source, target in rc.BINDS:
            self.config["services"][key]["volumes"].append(
                {"type": "bind", "source": source, "target": target, "read_only": True})
        self.actions = []
        self.network = "10.0.0.0/24"
        commands = patch.object(rc, "run", side_effect=self.local)
        commands.start()
        self.addCleanup(commands.stop)
        self.result = rc.candidate(TESTED, REFS, self.apk, SUBNET)
        self.record, self.stack, files = self.result
        self.raw = rc.encode(self.record).encode()
        self.observed = "\n".join(f"{k} {v['local_id']}" for k, v in self.record["images"].items())
        self.ledger = "\n".join(f"{i}|{digest}|f" for i, digest in enumerate(files.values(), 1))

    def local(self, *args, data=None):
        if args[:2] == ("git", "rev-parse"):
            return TESTED if "--verify" in args else HEAD
        if args[:2] in (("git", "diff"), ("git", "status")):
            return ""
        if args[:3] == ("docker", "image", "inspect"):
            return (args[-1] if args[-1] != PIN else "sha256:" + "b" * 64) + " linux/amd64"
        if args[:2] == ("docker", "compose"):
            if "config" in args:
                return json.dumps(self.config)
            self.assertEqual(json.loads(data), self.stack)
            action = args[args.index("-") + 1:]
            self.actions.append(action)
            return {"ps": "container", "exec": self.ledger}.get(action[0], "")
        if args[:2] == ("docker", "network"):
            return self.network if "inspect" in args else "testnetwork"
        if args[:2] == ("docker", "inspect"):
            return self.observed
        self.fail(f"unexpected command {args[:2]}")

    def test_immutable_image_references_only(self):
        self.assertEqual(rc.image(PIN)["kind"], "registry-digest")
        self.assertEqual(rc.image(REFS["api"])["kind"], "local-image-id")
        for ref in ("", "api:latest", "sha256:abc", PIN + ":tag", "user@host/" + PIN, "$TAG@" + REFS["api"]):
            with self.subTest(ref=ref), self.assertRaises(ValueError):
                rc.image(ref)
        with patch.object(rc, "run", side_effect=subprocess.CalledProcessError(1, ["docker"])):
            with self.assertRaises(subprocess.CalledProcessError):
                rc.image(REFS["api"])

    def test_only_clean_equivalent_source(self):
        for values in ([TESTED, HEAD, "dirty"], [TESTED, HEAD, "", "backend/Dockerfile"]):
            with patch.object(rc, "run", side_effect=values), self.assertRaises(ValueError):
                rc.source(TESTED)
        with self.assertRaises(ValueError):
            rc.source("main")

    def test_manifest_and_apk_are_recomputed_not_trusted(self):
        self.assertEqual(rc.check(self.raw, rc.sha(self.raw), self.apk), self.result)
        for path, value in ((("profile",), "signed"), (("apk", "signature"), "verified"),
                            (("apk", "declared", "version_code"), 0), (("images", "api", "local_id"), REFS["worker"]),
                            (("migrations", "version"), 0), (("source_commit",), TESTED)):
            changed = copy.deepcopy(self.record)
            node = changed
            for key in path[:-1]:
                node = node[key]
            node[path[-1]] = value
            raw = rc.encode(changed).encode()
            with self.subTest(path=path), self.assertRaises(ValueError):
                rc.check(raw, rc.sha(raw), self.apk)
        with self.assertRaisesRegex(ValueError, "digest mismatch"):
            rc.check(self.raw + b" ", rc.sha(self.raw), self.apk)
        self.apk.write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "artifact mismatch"):
            rc.check(self.raw, rc.sha(self.raw), self.apk)

    def test_configuration_and_history_drift(self):
        self.config["services"]["api"]["environment"]["REPORTS_ENABLED"] = "true"
        with self.assertRaisesRegex(ValueError, "artifact mismatch"):
            rc.check(self.raw, rc.sha(self.raw), self.apk)
        with tempfile.TemporaryDirectory() as root:
            path = Path(root) / "0001_demo.sql"
            path.write_bytes(b"SELECT 1;")
            original = rc.migration_files(Path(root))
            path.write_bytes(b"SELECT 1;\n")
            self.assertNotEqual(original, rc.migration_files(Path(root)))
            path.rename(Path(root) / "0002_gap.sql")
            with self.assertRaisesRegex(ValueError, "migration"):
                rc.migration_files(Path(root))

    def test_private_no_build_no_pull_and_cleanup(self):
        for service in self.stack["services"].values():
            self.assertNotIn("ports", service)
            self.assertNotIn("build", service)
            self.assertEqual(service["pull_policy"], "never")
        self.assertTrue(self.stack["networks"]["default"]["internal"])
        rc.rehearse(*self.result)
        self.assertEqual(self.actions[0][:4], ("up", "--no-build", "--pull", "never"))
        self.assertEqual(self.actions[-1], ("down", "--volumes"))

    def test_mismatch_after_start_always_tears_down(self):
        self.ledger = "1||t"
        with self.assertRaisesRegex(ValueError, "ledger"):
            rc.rehearse(*self.result)
        self.assertEqual(self.actions[-1], ("down", "--volumes"))
        self.observed = self.observed.replace("api ", "worker ")
        with self.assertRaisesRegex(ValueError, "identities"):
            rc.rehearse(*self.result)
        self.assertEqual(self.actions[-1], ("down", "--volumes"))

    def test_public_or_busy_subnet_never_starts(self):
        for subnet in ("8.8.8.0/24", "127.0.0.0/24", "10.67.85.0/30", "10.67.85.1/24"):
            with self.assertRaises(ValueError):
                rc.plan(REFS, subnet)
        self.network = "10.67.0.0/16"
        with self.assertRaisesRegex(ValueError, "in use"):
            rc.rehearse(*self.result)
        self.assertEqual(self.actions, [])

    def test_no_ambient_mount_or_service_access(self):
        api = self.config["services"]["api"]
        bind = {"type": "bind", "source": "/other", "target": "/other", "read_only": True}
        for key, value in (("network_mode", "host"), ("privileged", True), ("devices", ["demo"]),
                           ("secrets", ["demo"]), ("configs", ["demo"]), ("volumes", [bind])):
            with patch.dict(api, {key: value}), self.subTest(key=key), self.assertRaises(ValueError):
                rc.plan(REFS, SUBNET)
        self.config["services"]["migrate"]["volumes"][0]["read_only"] = False
        with self.assertRaises(ValueError):
            rc.plan(REFS, SUBNET)

    def test_remote_context_and_overrides_rejected(self):
        with patch.dict(os.environ, {"DOCKER_CONTEXT": "remote", "DOCKER_HOST": "unix:///demo"}, clear=True):
            with self.assertRaisesRegex(ValueError, "overrides"):
                rc.docker_socket()
        with patch.dict(os.environ, {}, clear=True), patch.object(subprocess, "run") as inspect:
            inspect.return_value.stdout = "ssh://example.invalid"
            with self.assertRaisesRegex(ValueError, "local Docker"):
                rc.docker_socket()


if __name__ == "__main__":
    unittest.main()
