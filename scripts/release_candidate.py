#!/usr/bin/env python3
"""Bind and rehearse a local, unsigned Animal SOS fixture. Never build, pull or deploy."""

import argparse
import functools
import hashlib
import ipaddress
import json
import os
import re
import secrets
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
APP = ("api", "worker", "admin")
SERVICES = (*APP, "postgres", "auth-keys", "migrate", "mailpit")
MIGRATIONS = "backend/db/migrations"
ANDROID = "mobile/androidApp/build.gradle.kts"
COMPOSE = "infra/compose.dev.yaml"
HELPERS = ("infra/scripts/init-auth-keys.sh", "infra/scripts/migrate.sql", "infra/scripts/migration-source.sh")
INPUTS = ("backend", "admin", ANDROID, COMPOSE, *HELPERS)
IMAGE_ID = r"sha256:[0-9a-f]{64}"
REPOSITORY = r"(?:[a-z0-9]+(?:[.-][a-z0-9]+)*:[0-9]{1,5}/)?[a-z0-9]+(?:[._/-][a-z0-9]+)*(?::[\w.-]+)?"

ALLOWED_SERVICE = {
    "build", "cap_drop", "command", "depends_on", "entrypoint", "environment", "healthcheck", "image",
    "network_mode", "networks", "platform", "ports", "read_only", "security_opt", "user", "volumes",
}
BINDS = {
    ("migrate", "./scripts/migrate.sql", "/migrations/run.sql"),
    ("migrate", "./scripts/migration-source.sh", "/migrations/source.sh"),
    ("migrate", "../backend/db/migrations", "/migrations/versions"),
    ("auth-keys", "./scripts/init-auth-keys.sh", "/scripts/init-auth-keys.sh"),
}


@functools.lru_cache(maxsize=1)
def docker_socket():
    # DOCKER_CONTEXT can take precedence over DOCKER_HOST. Resolve once and pin every command.
    if os.environ.get("DOCKER_CONTEXT") or os.environ.get("DOCKER_HOST"):
        raise ValueError("unset Docker host and context overrides before rehearsal")
    host = subprocess.run(["docker", "context", "inspect", "--format",
                           '{{(index .Endpoints "docker").Host}}'],
                          capture_output=True, text=True, check=True).stdout.strip()
    if not host.startswith("unix:///"):
        raise ValueError("rehearsal requires a local Docker socket")
    return host


def run(*args, data=None):
    # Never import operator Compose overrides or an environment file into this profile.
    env = {k: v for k, v in os.environ.items() if not k.startswith(("ANIMAL_SOS_", "COMPOSE_", "GIT_"))}
    if args[0] == "git":
        env.update(GIT_NO_REPLACE_OBJECTS="1", GIT_NO_LAZY_FETCH="1", GIT_OPTIONAL_LOCKS="0")
    if args[0] == "docker":
        env.pop("DOCKER_CONTEXT", None)
        env["DOCKER_HOST"] = docker_socket()
    return subprocess.run(args, cwd=ROOT, env=env, input=data, capture_output=True,
                          text=True, check=True).stdout.strip()


def encode(value):
    return json.dumps(value, sort_keys=True, indent=2) + "\n"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def source(tested):
    if not re.fullmatch("[0-9a-f]{40}", tested):
        raise ValueError("a full tested Git commit is required")
    if run("git", "rev-parse", "--verify", tested + "^{commit}") != tested:
        raise ValueError("tested revision is not a commit")
    head = run("git", "rev-parse", "HEAD")
    if run("git", "status", "--porcelain", "--untracked-files=all", "--", *INPUTS):
        raise ValueError("uncommitted runtime inputs")
    if run("git", "diff", "--name-only", tested, head, "--", *INPUTS):
        raise ValueError("runtime inputs differ from the tested revision")
    return head


def migration_files(directory):
    files = {}
    for number, path in enumerate(sorted(directory.iterdir()), 1):
        if (not re.fullmatch(rf"{number:04d}_[a-z][a-z0-9_]*\.sql", path.name)
                or path.is_symlink() or not path.is_file() or not path.stat().st_size):
            raise ValueError("unexpected, duplicate, missing or empty migration")
        files[path.name] = sha(path.read_bytes())
    if not files:
        raise ValueError("no migration files")
    return files


def apk_fixture(path):
    if path.suffix != ".apk" or not path.is_file() or not path.stat().st_size:
        raise ValueError("a nonempty local APK fixture is required")
    # The version is declared by this checkout, NOT read from or attested by fixture bytes.
    gradle = (ROOT / ANDROID).read_text(encoding="utf-8")
    package, = re.findall(r'^\s*applicationId = "([\w.]+)"$', gradle, re.M)
    code, = re.findall(r"^\s*versionCode = ([1-9][0-9]*)$", gradle, re.M)
    name, = re.findall(r'^\s*versionName = "([\w.-]+)"$', gradle, re.M)
    return {"kind": "synthetic-fixture", "signature": "not-verified", "sha256": sha(path.read_bytes()),
            "declared": {"package": package, "version_code": int(code), "version_name": name}}


def image(ref):
    if re.fullmatch(IMAGE_ID, ref):
        kind = "local-image-id"
    elif re.fullmatch(REPOSITORY + "@" + IMAGE_ID, ref, re.ASCII):
        kind = "registry-digest"
    else:
        raise ValueError("expected an immutable local image ID or repository@sha256 digest")
    local_id, platform = run("docker", "image", "inspect", "--format",
                             "{{.Id}} {{.Os}}/{{.Architecture}}", ref).split()
    if not re.fullmatch(IMAGE_ID, local_id) or (kind == "local-image-id" and local_id != ref):
        raise ValueError("local image identity mismatch")
    return {"kind": kind, "reference": ref, "local_id": local_id, "platform": platform}


def plan(refs, subnet):
    net = ipaddress.IPv4Network(subnet)
    if net.prefixlen != 24 or not any(net.subnet_of(ipaddress.IPv4Network(block))
                                      for block in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")):
        raise ValueError("choose a free private IPv4 /24")
    config = json.loads(run("docker", "compose", "--env-file", os.devnull, "-p", "asos-candidate",
                            "-f", COMPOSE, "config", "--format", "json", "--no-path-resolution", "--no-env-resolution"))
    if config.get("secrets") or config.get("configs"):
        raise ValueError("unexpected external configuration")
    services = {key: config["services"][key] for key in SERVICES}
    volumes = {}
    binds = set()
    for key, service in services.items():
        isolated = service.get("network_mode") == "none" and not service.get("networks")
        private = service.get("networks") == {"default": None} and "network_mode" not in service
        if (service.keys() - ALLOWED_SERVICE or not (isolated if key == "auth-keys" else private)
                or service.get("security_opt", []) not in ([], ["no-new-privileges:true"])):
            raise ValueError("unexpected service options or network")
        if key in APP:
            service["image"] = refs[key]
        service.pop("build", None)
        service.pop("ports", None)
        service["pull_policy"] = "never"
        for mount in service.get("volumes", []):
            if mount["type"] == "volume":
                volumes[mount["source"]] = {}  # no existing project or external volume names
            elif mount["type"] == "bind" and mount.get("read_only") is True:
                binds.add((key, mount["source"], mount["target"]))
                mount["bind"] = {"create_host_path": False}
            else:
                raise ValueError("unexpected runtime mount")
    if binds != BINDS:
        raise ValueError("unexpected or missing read-only bind")
    services["api"]["environment"]["SMTP_MODE"] = "off"
    services["worker"]["environment"]["WORKER_DELIVERY_ENABLED"] = "false"
    network = {"internal": True, "ipam": {"config": [{"subnet": subnet}]}}
    return {"services": services, "networks": {"default": network}, "volumes": volumes}


def candidate(tested, refs, apk, subnet):
    head = source(tested)
    stack = plan(refs, subnet)
    files = migration_files(ROOT / MIGRATIONS)
    helpers = {path: sha((ROOT / path).read_bytes()) for path in HELPERS}
    images = {name: image(service["image"]) for name, service in stack["services"].items()}
    manifest = {
        "profile": "local-rehearsal-v1", "source_commit": head, "tested_commit": tested,
        "images": images, "subnet": subnet,
        "configuration_sha256": sha(encode([stack, helpers]).encode()),
        "migrations": {"version": len(files), "manifest_sha256": sha(encode(files).encode())},
        "apk": apk_fixture(apk),
    }
    return manifest, stack, files


def check(raw, digest, apk):
    # The expected digest must come from retained evidence, not the file being checked.
    if sha(raw) != digest:
        raise ValueError("manifest digest mismatch")
    record = json.loads(raw)
    if (record["profile"] != "local-rehearsal-v1" or record["apk"]["kind"] != "synthetic-fixture"
            or record["apk"]["signature"] != "not-verified"):
        raise ValueError("only synthetic local rehearsal is supported")
    refs = {key: record["images"][key]["reference"] for key in APP}
    result = candidate(record["tested_commit"], refs, apk, record["subnet"])
    if encode(result[0]).encode() != raw:
        raise ValueError("candidate identity, configuration, or artifact mismatch")
    return result


def rehearse(manifest, stack, files):
    ids = run("docker", "network", "ls", "-q").split()
    ranges = run("docker", "network", "inspect", "--format",
                 "{{range .IPAM.Config}}{{println .Subnet}}{{end}}", *ids)
    subnet = ipaddress.ip_network(manifest["subnet"])
    if any(subnet.overlaps(ipaddress.ip_network(cidr)) for cidr in ranges.split()):
        raise ValueError("rehearsal subnet is in use")
    project = "asos-candidate-" + secrets.token_hex(8)

    def compose(*args):
        return run("docker", "compose", "--env-file", os.devnull, "-p", project,
                   "--project-directory", str(ROOT / "infra"), "-f", "-", *args, data=encode(stack))

    try:
        compose("up", "--no-build", "--pull", "never", "--wait", "--wait-timeout", "120")
        containers = compose("ps", "--all", "--quiet").split()
        observed = run("docker", "inspect", "--format",
                       '{{index .Config.Labels "com.docker.compose.service"}} {{.Image}}', *containers)
        expected = [f"{key} {value['local_id']}" for key, value in manifest["images"].items()]
        if sorted(observed.splitlines()) != sorted(expected):
            raise ValueError("running image identities differ from the candidate")
        ledger = compose("exec", "-T", "postgres", "psql", "-XAtq", "-U", "animalsos", "-d", "animalsos",
                         "-c", "SELECT version,sha256,legacy_unverified FROM public.schema_migrations ORDER BY version")
        if ledger.splitlines() != [f"{i}|{digest}|f" for i, digest in enumerate(files.values(), 1)]:
            raise ValueError("applied migration ledger differs from the candidate")
    finally:
        compose("down", "--volumes")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    create = commands.add_parser("create", help="write manifest to stdout and retained SHA-256 to stderr")
    create.add_argument("--tested-commit", required=True, help="full Git revision of the tested image inputs")
    for key in APP:
        create.add_argument("--" + key, required=True, help="pretested local ID or repository@sha256 digest")
    create.add_argument("--subnet", required=True, help="free private IPv4 /24 for the disposable project")
    create.add_argument("--apk", type=Path, required=True, help="synthetic .apk fixture, never installed")
    for action in ("check", "rehearse"):
        command = commands.add_parser(action, help="verify inputs" + (" and boot locally" if action == "rehearse" else ""))
        command.add_argument("manifest", type=Path)
        command.add_argument("--apk", type=Path, required=True)
        command.add_argument("--sha256", required=True, help="independently retained manifest SHA-256")
    args = parser.parse_args()
    try:
        if args.action == "create":
            refs = {key: getattr(args, key) for key in APP}
            record, _, _ = candidate(args.tested_commit, refs, args.apk, args.subnet)
            raw = encode(record).encode()
            sys.stdout.buffer.write(raw)
            print(sha(raw), file=sys.stderr)
        else:
            result = check(args.manifest.read_bytes(), args.sha256, args.apk)
            if args.action == "rehearse":
                rehearse(*result)
                print("No-build/no-pull startup: ready; runtime IDs and migration ledger matched; removed project.")
            print("Local rehearsal identity matched. No signed APK or deployment approval.")
    except (ValueError, KeyError, TypeError, OSError, subprocess.CalledProcessError) as exc:
        reason = str(exc) if isinstance(exc, ValueError) else "invalid or missing input"
        if isinstance(exc, subprocess.CalledProcessError):
            reason = f"{' '.join(exc.cmd[:2])} failed (exit {exc.returncode})"
        parser.exit(1, f"{parser.prog}: {reason}\n")


if __name__ == "__main__":
    main()
