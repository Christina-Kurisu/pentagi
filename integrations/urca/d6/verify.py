"""Check recorded D6 evidence and historical D5 source identities offline."""
from hashlib import sha256
import json
from pathlib import Path

root = Path(__file__).resolve().parents[3]
base = root / "integrations/urca/evidence/d6"


def verify():
    if not __debug__:
        raise RuntimeError("assertions required")
    for stage in ("D6", "D5"):
        manifest = json.loads((root / f"URCA_{stage}_FIXTURE_VALIDATION.json").read_text())
        assert manifest["live_release"] == "pending"
        for name, digest in manifest["files"].items():
            path = (root / name).resolve()
            assert path.is_relative_to(root)
            previous = base / "predecessor-sources" / (name + ".snapshot")
            if stage == "D5" and previous.is_file():
                path = previous
            assert sha256(path.read_bytes()).hexdigest() == digest, name
    for name, marker in {
        "assisted": "one confirmed inspection, ten explicit generations, zero follow-up submissions",
        "route": "--- PASS: TestURCA_ManualAssist_RejectsUnreviewedFieldsAndMissingAccess",
        "host": "provider_calls=1 model_runtime_absent=true",
        "ui": "25 passed",
    }.items():
        record = (base / (name + ".txt")).read_text()
        assert marker in record and "FAIL" not in record
    faults = (base / "mutations.txt").read_text().splitlines()
    assert len(set(faults)) == 6 and all(s.startswith("Mutation detected ") for s in faults)
    print("D6 fixtures verified. D5 source identities verified. Live release pending.")


if __name__ == "__main__":
    verify()
