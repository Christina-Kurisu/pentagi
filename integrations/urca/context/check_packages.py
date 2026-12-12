import argparse
import hashlib
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (536870912, 536870912))
    resource.setrlimit(resource.RLIMIT_CPU, (20, 20))


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--output", type=Path, required=True)
    out = p.parse_args().output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    results = []
    for name, reason in [("context_whitespace", "context artifact drift"), ("common_import_drift", "common import drift"), ("common_profile_weakening", "raw artifact digest: json-profile.json"), ("remote_context_reference", "unapproved context reference"), ("context_reference_cycle", "cyclic common reference"), ("duplicate_schema_identity", "duplicate_key")]:
        with tempfile.TemporaryDirectory(prefix="urca-u12-package-") as tmp:
            contract = Path(tmp) / "contract"
            shutil.copytree(ROOT / "urca/contracts/v0", contract)
            path = contract / "context.schema.json"
            if name == "context_whitespace":
                path.write_bytes(path.read_bytes() + b"\n")
            elif name == "common_import_drift":
                path = contract / "common.schema.json"
                path.write_bytes(path.read_bytes() + b"\n")
            elif name == "common_profile_weakening":
                path = contract / "json-profile.json"
                value = json.loads(path.read_text())
                value["allowed_keywords"].append("format")
                path.write_text(json.dumps(value))
            else:
                value = json.loads(path.read_text())
                if name == "remote_context_reference":
                    value["$defs"]["LiveContext"]["properties"]["project_ref"]["$ref"] = "https://urca.invalid/other.schema"
                elif name == "context_reference_cycle":
                    value["$defs"]["LiveContext"]["properties"]["project_ref"]["$ref"] = "#/$defs/LiveContext"
                path.write_text(json.dumps(value))
                if name == "duplicate_schema_identity":
                    text = path.read_text()
                    path.write_text(text.replace('"$id":', '"$id":"urn:urca:discarded", "$id":', 1))
                manifest = json.loads((contract / "context-manifest.json").read_text())
                manifest["artifacts"]["context.schema.json"] = {"bytes":path.stat().st_size,"sha256":hashlib.sha256(path.read_bytes()).hexdigest()}
                (contract / "context-manifest.json").write_text(json.dumps(manifest))
            env = os.environ.copy()
            env["URCA_U12_CONTRACT_DIR"] = str(contract)
            child = subprocess.Popen([sys.executable,str(HERE / "check.py"),"--check-package-only"],env=env,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=limits)
            try:
                text, _ = child.communicate(timeout=30)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid,signal.SIGKILL)
                child.communicate()
                raise AssertionError("package control timed out: " + name)
            assert child.returncode != 0 and reason in text, name + "\n" + text[-2000:]
            (out / (name + ".log")).write_text(text)
            results.append({"case":name,"expected_failure_observed":True,"reason":reason})
            print(name,"passed",flush=True)
    (out / "results.json").write_text(json.dumps(results,indent=2)+"\n")


if __name__ == "__main__":
    main()
