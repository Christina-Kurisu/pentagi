"""Check the D9 receipt without opening any services."""
from hashlib import sha256
import json
from pathlib import Path

root = Path(__file__).resolve().parents[3]
manifest = json.loads((root / "URCA_D9_REVIEW_VALIDATION.json").read_text())
for name, digest in manifest["files"].items():
    path = (root / name).resolve()
    if not path.is_relative_to(root) or sha256(path.read_bytes()).hexdigest() != digest:
        raise SystemExit(f"Changed D9 input or receipt: {name}")

groups = {
    (1, 2, 1, 0): ["manual", "bounded", "duplicate", "partial"],
    (1, 3, 2, 1): ["assisted"],
    (0, 0, 0, 0): ["no opt in", "expired review", "cancel before", "foreign owner", "changed subject"],
    (1, 0, 0, 0): ["lost response", "cancel after", "changed after", "expired after", "revoked"],
}
expected = [
    f"{case} submissions={s} lookups={l} pages={p} generations={g}"
    for (s, l, p, g), cases in groups.items() for case in cases
]
expected.extend(["Mutation detected expired_review", "Mutation detected lost_response"])
lines = (root / "integrations/urca/evidence/d9/results.txt").read_text().splitlines()
if sorted(lines) != sorted(expected):
    raise SystemExit("Unexpected case, budget or mutation result")
print("Verified 15 D9 cases, two mutation checks and recorded file hashes.")
