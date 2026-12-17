#!/usr/bin/env python3
"""Run one scoped Watchtower update on a drained Linux Compose relay.

The deployment owns Docker. Kessoku only supplies a read-only status command.
Exit 0 means updated or unchanged, 2 means restored and paused, and other
non-zero exits require inspection. Admission is never resumed by this tool.
"""
import argparse
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid

COMPOSE = ["docker", "compose", "-f", "compose.yaml", "-f", "compose.watchtower.yaml"]
PIN = Path("compose.rollback.yaml")
WT = "com.centurylinklabs.watchtower."


def run(*args, timeout=30):
    return subprocess.check_output(args, text=True, timeout=timeout).strip()


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def container():
    return run(*COMPOSE, "ps", "--all", "--quiet", "hbbr")


def inspect(cid, key):
    return json.loads(run("docker", "inspect", "--type", "container", "--format",
                          "{{json ." + key + "}}", cid))


def status(reader, node):
    s = json.loads(run(reader, node, timeout=10))
    require(s["node"] == node and s["identity"] and s["generation"] > 0,
            "Unexpected node in the status response")
    return s


def require_idle(s):
    require(s["current"] and s["drained"] and s["sessions"] == 0 and s["spare"],
            "Wait for confirmed drain, zero sessions, a fresh heartbeat and a spare relay")


def same_identity(a, b):
    return all(a[k] == b[k] for k in ("node", "identity", "generation"))


def confirmed(reader, old, expected, previous, timeout):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        cid = container()
        if not cid or inspect(cid, "State.Status") in ("exited", "dead", "restarting"):
            return False
        s = status(reader, old["node"])
        require(same_identity(old, s), "Pairing changed, inspect locally")
        require(s["drained"] and not s["sessions"], "Drain changed, refusing to restart")
        if (s["current"] and s["sequence"] > old["sequence"] and
                s["process"] not in previous and inspect(cid, "State.Running")):
            return not expected or s["version"] == expected
        time.sleep(2)
    return False


def update(args):
    require(not PIN.exists(), "Rollback pin exists. Verify the previous recovery first")
    host = os.environ.get("DOCKER_HOST", "unix:///var/run/docker.sock")
    require(host.startswith("unix:///") and not os.environ.get("DOCKER_CONTEXT"),
            "Use an explicit local Docker socket without DOCKER_CONTEXT")
    os.environ["DOCKER_HOST"] = host
    cid = container()
    require(cid and "\n" not in cid and inspect(cid, "State.Running"),
            "Expected exactly one running hbbr")
    labels = inspect(cid, "Config.Labels")
    node = str(uuid.UUID(labels["io.starrydesk.fleet.node"]))
    scope = "kessoku-" + node
    require(labels.get(WT + "enable") == "true" and labels.get(WT + "scope") == scope,
            "Install the scoped Compose overlay first")
    name = inspect(cid, "Name").lstrip("/")
    require(name and not name.startswith("-"), "Invalid Compose service name")
    old = status(args.status, node)
    require_idle(old)
    # Wait through one more report after drain. The last active report can
    # predate the final session bytes by one heartbeat.
    end = time.monotonic() + 55
    while True:
        time.sleep(2)
        s = status(args.status, node)
        require_idle(s)
        require(same_identity(old, s) and s["process"] == old["process"],
                "Source worker changed during drain")
        if s["sequence"] > old["sequence"]:
            old = s
            break
        require(time.monotonic() < end, "No new drained heartbeat")
    require(container() == cid, "Container changed during drain")
    image = inspect(cid, "Image")
    backup = "kessoku-local/relay-rollback:" + node
    run("docker", "image", "tag", image, backup)
    version = run("docker", "version", "--format", "{{.Server.APIVersion}}")
    # Never inherit registry cleanup, hooks or notification settings from a
    # separate Watchtower installation. Keep its scope restricted to this node.
    env = {k: os.environ[k] for k in ("PATH", "HOME", "DOCKER_CONFIG", "DOCKER_HOST")
           if k in os.environ}
    result = subprocess.run([args.watchtower, "--host", host, "--api-version", version,
                             "--scope", scope, "--label-enable", "--run-once", "--no-color",
                             name], env=env, timeout=600)
    if container() == cid and inspect(cid, "State.Running"):
        require(result.returncode == 0 and (not args.expect or old["version"] == args.expect),
                "No replacement observed. Check the registry and Watchtower logs")
        print("Unchanged. Still drained.")
        return 0
    if confirmed(args.status, old, args.expect, {old["process"]}, args.timeout):
        print("Replacement confirmed. Still drained. Verify service before resuming.")
        return 0
    # Only restore the exact local image, never re-pull a mutable tag.
    latest = status(args.status, node)
    require(same_identity(old, latest) and latest["drained"] and latest["sessions"] == 0,
            "Drain or identity changed. Inspect locally before recovery")
    require(run("docker", "image", "inspect", backup, "--format", "{{.Id}}") == image,
            "Rollback image changed")
    with PIN.open("x") as out:
        out.write('services:\n  hbbr:\n    image: ' + backup +
                  '\n    labels:\n      com.centurylinklabs.watchtower.enable: "false"\n')
    subprocess.run([*COMPOSE, "-f", str(PIN), "up", "--pull", "never", "--no-deps",
                    "--no-build", "--force-recreate", "-d", "hbbr"], check=True, timeout=180)
    require(inspect(container(), "Image") == image and
            confirmed(args.status, latest, old["version"], {old["process"], latest["process"]}, args.timeout),
            "Rollback could not be confirmed. Keep drained and inspect the node")
    print("Previous image restored. Updates paused. Keep compose.rollback.yaml in use.")
    return 2


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--status", required=True, help="Local executable taking the relay UUID")
    parser.add_argument("--watchtower", default="watchtower", help="Path to the Watchtower binary")
    parser.add_argument("--expect", required=True, help="Expected full worker version")
    parser.add_argument("--timeout", type=int, default=105, help="Heartbeat timeout in seconds")
    args = parser.parse_args()
    try:
        require(60 <= args.timeout <= 600, "Timeout must be between 60 and 600 seconds")
        with Path("compose.watchtower.yaml").open() as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            sys.exit(update(args))
    except (RuntimeError, ValueError, KeyError, OSError, subprocess.SubprocessError) as err:
        sys.exit(str(err))
