#!/usr/bin/env python3
"""Apply a pinned local REA fork profile to a fresh git archive."""
import argparse
import hashlib
import json
import os
import stat
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parent.parent


def verify(root, profile):
    for name, pin in profile["files"].items():
        path = root / name
        info = path.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size != pin["bytes"]:
            raise ValueError("source profile refused: " + name)
        if hashlib.sha256(path.read_bytes()).hexdigest() != pin["sha256"]:
            raise ValueError("source profile refused: " + name)
    entries = []
    total = 0
    tree = profile["source_tree"]
    for directory in tree["roots"]:
        for path in (root / directory).rglob("*"):
            info = path.lstat()
            if stat.S_ISDIR(info.st_mode):
                continue
            if not stat.S_ISREG(info.st_mode):
                raise ValueError("source tree must contain regular files")
            data = path.read_bytes()
            total += len(data)
            entries.append(f"{path.relative_to(root).as_posix()}\0{len(data)}\0{hashlib.sha256(data).hexdigest()}\n")
            if len(entries) > tree["files"] or total > tree["bytes"]:
                raise ValueError("source tree extent refused")
    digest = hashlib.sha256("".join(sorted(entries)).encode()).hexdigest()
    if len(entries) != tree["files"] or total != tree["bytes"] or digest != tree["sha256"]:
        raise ValueError("source tree commitment refused")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="absolute path to a fresh pinned REA git archive")
    parser.add_argument("--profile", choices=["admission", "x64dbg-observation", "debugger-semantic", "debugger-lifecycle", "debugger-audit", "debugger-lab"], default="admission")
    options = parser.parse_args()
    root = options.root
    if not root.is_absolute() or not root.is_dir() or (root / ".git").exists():
        parser.error("select an absolute isolated archive directory without .git")
    base = json.loads((REPO / "backend/internal/reaqual/testdata/profile.json").read_text())
    integrated = json.loads((REPO / "backend/internal/reaqual/testdata/integrated-profile.json").read_text())
    verify(root, base)
    patch = HERE / "fixed-owner-v1.patch"
    environment = {key: value for key, value in os.environ.items() if not key.startswith("GIT_")}
    environment["GIT_CEILING_DIRECTORIES"] = str(root)
    subprocess.run(["git", "apply", "--check", str(patch)], cwd=root, check=True, env=environment)
    for source in sorted((HERE / "overlay").rglob("*")):
        if not source.is_file():
            continue
        destination = root / source.relative_to(HERE / "overlay")
        destination.parent.mkdir(parents=True, exist_ok=True)
        with destination.open("xb") as output:
            output.write(source.read_bytes())
    subprocess.run(["git", "apply", str(patch)], cwd=root, check=True, env=environment)
    verify(root, integrated)
    if options.profile in ("x64dbg-observation", "debugger-semantic", "debugger-lifecycle", "debugger-audit", "debugger-lab"):
        for source in sorted((HERE / "x64dbg-overlay").rglob("*")):
            if not source.is_file():
                continue
            destination = root / source.relative_to(HERE / "x64dbg-overlay")
            destination.parent.mkdir(parents=True, exist_ok=True)
            with destination.open("xb") as output:
                output.write(source.read_bytes())
        observation = json.loads((REPO / "backend/internal/reaqual/testdata/x64dbg-profile.json").read_text())
        verify(root, observation)
    if options.profile in ("debugger-semantic", "debugger-lifecycle", "debugger-audit", "debugger-lab"):
        semantic_patch = HERE / "semantic-v1.patch"
        subprocess.run(["git", "apply", "--check", str(semantic_patch)], cwd=root, check=True, env=environment)
        for source in sorted((HERE / "semantic-overlay").rglob("*")):
            if not source.is_file():
                continue
            destination = root / source.relative_to(HERE / "semantic-overlay")
            destination.parent.mkdir(parents=True, exist_ok=True)
            with destination.open("xb") as output:
                output.write(source.read_bytes())
        subprocess.run(["git", "apply", str(semantic_patch)], cwd=root, check=True, env=environment)
        semantic = json.loads((REPO / "backend/internal/reaqual/testdata/semantic-profile.json").read_text())
        verify(root, semantic)
    if options.profile in ("debugger-lifecycle", "debugger-audit", "debugger-lab"):
        lifecycle_patch = HERE / "lifecycle-v1.patch"
        subprocess.run(["git", "apply", "--check", str(lifecycle_patch)], cwd=root, check=True, env=environment)
        for source in sorted((HERE / "lifecycle-overlay").rglob("*")):
            if not source.is_file():
                continue
            destination = root / source.relative_to(HERE / "lifecycle-overlay")
            destination.parent.mkdir(parents=True, exist_ok=True)
            with destination.open("xb") as output:
                output.write(source.read_bytes())
        subprocess.run(["git", "apply", str(lifecycle_patch)], cwd=root, check=True, env=environment)
        lifecycle = json.loads((REPO / "backend/internal/reaqual/testdata/lifecycle-profile.json").read_text())
        verify(root, lifecycle)
    if options.profile in ("debugger-audit", "debugger-lab"):
        audit_patch = HERE / "audit-v1.patch"
        subprocess.run(["git", "apply", "--check", str(audit_patch)], cwd=root, check=True, env=environment)
        subprocess.run(["git", "apply", str(audit_patch)], cwd=root, check=True, env=environment)
        audit = json.loads((REPO / "backend/internal/reaqual/testdata/audit-profile.json").read_text())
        verify(root, audit)
    if options.profile == "debugger-lab":
        lab_patch = HERE / "real-lab-v1.patch"
        subprocess.run(["git", "apply", "--check", str(lab_patch)], cwd=root, check=True, env=environment)
        subprocess.run(["git", "apply", str(lab_patch)], cwd=root, check=True, env=environment)
        for source in sorted((HERE / "real-lab-overlay").rglob("*")):
            if not source.is_file():
                continue
            destination = root / source.relative_to(HERE / "real-lab-overlay")
            destination.parent.mkdir(parents=True, exist_ok=True)
            with destination.open("xb") as output:
                output.write(source.read_bytes())
        lab = json.loads((REPO / "backend/internal/reaqual/testdata/lab-profile.json").read_text())
        verify(root, lab)
    print("Applied and verified " + options.profile + " source; build before using it. Application activation remains disabled.")


if __name__ == "__main__":
    main()
