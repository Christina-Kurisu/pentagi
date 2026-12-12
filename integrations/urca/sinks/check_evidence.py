#!/usr/bin/env python3
import argparse
import importlib.util
import json
from pathlib import Path
import shutil
import tempfile

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("sink_validator", HERE / "validate.py")
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("evidence", type=Path)
    args = parser.parse_args()
    root = args.evidence.resolve()
    results = []
    for profile in ("minimal", "metadata", "capture"):
        checker.validate(root / profile)
    for name, profile, file in [
        ("missing_body_capture", "capture", "gateway-stdout.json"),
        ("unexpected_metadata_body", "metadata", "gateway-stdout.json"),
        ("concealed_bearer_capture", "capture", "run.json"),
        ("body_bound_claim", "minimal", "cases.json"),
        ("extra_provider_effect", "minimal", "provider.jsonl"),
        ("unfinished_cleanup", "minimal", "run.json"),
        ("cross_scope_disclosure", "capture", "cases.json"),
        ("private_material_export", "minimal", "private.json"),
    ]:
        with tempfile.TemporaryDirectory(prefix="urca-u035-evidence-") as work:
            case = Path(work) / "case"
            shutil.copytree(root / profile, case)
            path = case / file
            if name == "missing_body_capture":
                path.write_text('""\n')
            elif name == "unexpected_metadata_body":
                path.write_text(json.dumps("URCA_NATIVE_MARKER_metadata"))
            elif name == "private_material_export":
                path.write_text('{}\n')
            elif name == "extra_provider_effect":
                text = path.read_text()
                path.write_text(text + text.splitlines()[0] + "\n")
            else:
                value = json.loads(path.read_text())
                if name == "concealed_bearer_capture":
                    value["raw_credential_hits"]["gateway-stdout"]["bearer_tokens"] = 0
                elif name == "unfinished_cleanup":
                    value["cleanup"][0]["verified_absent"] = False
                elif name == "body_bound_claim":
                    next(c for c in value if c["name"] == "padded-body-18731-16385")["response"]["status"] = 200
                elif name == "cross_scope_disclosure":
                    c = next(c for c in value if c["name"] == "cross-scope-read")
                    c["response"]["json"]["result"]["structuredContent"]["code"] = "allowed"
                path.write_text(json.dumps(value))
            try:
                checker.validate(case)
            except AssertionError as e:
                results.append({"case": name, "expected_failure_observed": True, "reason": str(e)})
            else:
                raise AssertionError("evidence mutation survived: " + name)
    print(json.dumps({"baseline_profiles_passed": 3, "mutations": results}, indent=2))


if __name__ == "__main__":
    main()
