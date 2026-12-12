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
    mutations = [
        ("baseline", None, None),
        ("decoded_duplicate", 'if key in value:', 'if False and key in value:'),
        ("unsafe_number", 'if not -9007199254740991 <= value <= 9007199254740991:', 'if False and not -9007199254740991 <= value <= 9007199254740991:'),
        ("negative_zero", 'if token == "-0":', 'if False and token == "-0":'),
        ("fraction", 'raise WireError("number_lexeme")', 'return 1'),
        ("constant", 'raise WireError("non_json_constant")', 'return None'),
        ("unicode_scalar", 'item.encode("utf-8", errors="strict")', 'item.encode("utf-8", errors="surrogatepass")'),
        ("body_bound", 'if len(raw) > max_bytes:', 'if False and len(raw) > max_bytes:'),
        ("depth_bound", 'if depth > 32:', 'if False and depth > 32:'),
        ("node_bound", 'if nodes > 4096:', 'if False and nodes > 4096:'),
        ("unknown_control", "schema", "unknown_control"),
        ("uint64_bound", "schema", "uint64_bound"),
        ("hex_canonicality", "schema", "hex_canonicality"),
        ("contract_version", "schema", "contract_version"),
        ("alias_mapping", "schema", "alias_mapping"),
        ("library_root", "schema", "library_root"),
    ]
    results = []
    for name, old, new in mutations:
        with tempfile.TemporaryDirectory(prefix="urca-u11-mutant-") as tmp:
            work = Path(tmp)
            contract = work / "contract"
            shutil.copytree(ROOT / "urca/contracts/v0", contract)
            for file in ("wire.py", "wire_test.py"):
                shutil.copyfile(HERE / file, work / file)
            if old == "schema":
                path = contract / "common.schema.json"
                s = json.loads(path.read_text())
                defs = s["$defs"]
                if new == "unknown_control": defs["CapabilityIdentity"]["additionalProperties"] = True
                elif new == "uint64_bound": defs["DecimalU64"]["pattern"] = defs["DecimalU64"]["pattern"].replace("18446744073709551615", "18446744073709551616")
                elif new == "hex_canonicality": defs["HexU64"]["pattern"] = "^0x[0-9a-f]{1,16}$"
                elif new == "contract_version": defs["CapabilityIdentity"]["properties"]["contract_version"]["const"] = "0.1.1"
                elif new == "alias_mapping": defs["CapabilityIdentity"]["oneOf"][0]["properties"]["alias"]["const"] = "runtime_modules_observe"
                elif new == "library_root": s["not"] = False
                path.write_text(json.dumps(s))
            elif old:
                path = work / "wire.py"
                source = path.read_text()
                assert source.count(old) == 1, name
                path.write_text(source.replace(old, new))
            env = os.environ.copy()
            env["URCA_U11_CONTRACT_DIR"] = str(contract)
            process = subprocess.Popen([sys.executable, "-m", "unittest", "wire_test"], cwd=work, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output, _ = process.communicate(timeout=30)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.communicate()
                raise AssertionError("mutant timed out: " + name)
            (out / (name + ".log")).write_text(output)
            detected = process.returncode == 0 if old is None else process.returncode != 0 and "FAIL:" in output
            assert detected, name + "\n" + output[-2000:]
            results.append({"case": name, "exit_code": process.returncode, "baseline_passed" if old is None else "expected_failure_observed": True})
            print(name, "passed", flush=True)
            (out / "results.json").write_text(json.dumps(results, indent=2) + "\n")
    controls = []
    for name, reason in [("raw_schema_whitespace", "raw artifact digest"), ("unknown_keyword", "unapproved schema keyword"), ("remote_reference", "unapproved schema reference"), ("reference_cycle", "cyclic common reference"), ("regex_extension", "unapproved regex subset"), ("unsafe_schema_number", "unsafe_integer")]:
        with tempfile.TemporaryDirectory(prefix="urca-u11-package-") as tmp:
            contract = Path(tmp) / "contract"
            shutil.copytree(ROOT / "urca/contracts/v0", contract)
            path = contract / "common.schema.json"
            if name == "raw_schema_whitespace":
                path.write_bytes(path.read_bytes() + b"\n")
            else:
                s = json.loads(path.read_text())
                if name == "unknown_keyword": s["$defs"]["UnicodeText"]["format"] = "uri"
                elif name == "remote_reference": s["$defs"]["ClientOperationKey"]["$ref"] = "https://urca.invalid/unapproved.schema"
                elif name == "reference_cycle": s["$defs"]["ClientOperationKey"]["$ref"] = "#/$defs/ClientOperationKey"
                elif name == "regex_extension": s["$defs"]["DomainRef"]["pattern"] = "(?=a)a"
                elif name == "unsafe_schema_number": s["$defs"]["SafeInteger"]["maximum"] = 18446744073709551615
                path.write_text(json.dumps(s))
                manifest = json.loads((contract / "manifest.json").read_text())
                manifest["artifacts"]["common.schema.json"] = {"bytes":path.stat().st_size,"sha256":hashlib.sha256(path.read_bytes()).hexdigest()}
                (contract / "manifest.json").write_text(json.dumps(manifest))
            process = subprocess.Popen([sys.executable, str(HERE / "check.py"), "--package", str(contract), "--check-package-only"], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output, _ = process.communicate(timeout=30)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.communicate()
                raise AssertionError("package control timed out: " + name)
            assert process.returncode != 0 and reason in output, name + "\n" + output[-2000:]
            (out / (name + ".log")).write_text(output)
            controls.append({"case":name,"expected_failure_observed":True,"reason":reason})
            print(name, "passed", flush=True)
    (out / "package-controls.json").write_text(json.dumps(controls, indent=2) + "\n")


if __name__ == "__main__":
    main()
