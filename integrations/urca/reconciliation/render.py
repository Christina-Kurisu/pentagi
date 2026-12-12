#!/usr/bin/env python3
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]


def render(model):
    lines = [
        "# URCA U1 milestone plan: contract baseline",
        "",
        "Status: ready to enter U1; all units below are planned and none is completed by this plan. U0 completed its inventory, draft, isolated feasibility, implementation selection and reconciliation scopes on 2026-12-10. [The U0 completion record](URCA_U0_COMPLETION_VALIDATION.json) and [reconciled baseline](URCA_CONTRACT_BASELINE.md) are entry evidence. Next: U1.1 version identity and exact JSON vocabulary.",
        "",
        "## Objective and entry",
        "",
        "Freeze a supported 0.1.0 contract and independent conformance corpus for the first five canonical aliases, two fixture realizations and selected private single-writer profile. Keep canonical meaning, originating authority, research/native/transport identity, retained bytes and independent outcomes intact. This stage creates contract evidence, not a production server or a native/model deployment.",
        "",
        "Entry consumes [implementation decisions](URCA_IMPLEMENTATION_DECISIONS.md), [reconciled machine-readable contracts](URCA_CONTRACT_BASELINE.json), [traceability](URCA_U0_TRACEABILITY.md), the frozen [original examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) and [gateway feasibility record](URCA_GATEWAY_COMPATIBILITY.md). No unresolved preference blocks entry. Runtime blockers remain assigned to their owning stages and cannot be marked passed by schema validation.",
        "",
        "U1 may create contract-only files under `urca/contracts/v0/`; U2 creates the independent Go module and runtime after U1 exit. The U0.4 module-creation decision is unchanged. Do not alter PentAGI behavior, existing REA profiles, provider labs, historical journals or frozen probe artifacts as contract setup.",
        "",
        "This is the active execution plan. U0.5 preserves its initial text in the completion evidence before later units update their status here. The reconciled baseline records the initial entry graph; later progress must not rewrite that historical snapshot or be erased by regenerating it.",
        "",
        "## Execution order",
        "",
        "| Unit | Focus | Dependencies | Status |",
        "| --- | --- | --- | --- |",
    ]
    for u in model["u1_milestones"]:
        lines.append(f"| {u['id']} | {u['title']} | {', '.join(u['depends_on']) or 'U0 completion'} | Planned |")
    lines += ["", "Follow dependencies; U1.6, U1.7 and U1.8 can be reviewed independently after their shared prerequisites. Each unit needs its own artifact/check evidence and an honest exit; the table is not implementation proof. Do not start U2 runtime code until U1.11 closes the stage and supplies its smaller milestones.", ""]
    for u in model["u1_milestones"]:
        lines += [f"## {u['id']} {u['title']}", "", "Objective: " + u["objective"], "", "Prerequisites: " + (", ".join(u["depends_on"]) if u["depends_on"] else "completed U0 inputs above") + ".", "", "Affected contracts/source: " + u["affected_source_contracts"], "", "Deliverables: " + ", ".join("`" + p + "`" for p in u["deliverables"]) + ".", "", "Reuse: " + u["reuse"], "", "Validation: " + u["validation"], "", "Failure and exit: " + u["failure_and_exit"], ""]
    lines += ["## Stage exit and deferred behavior", "", "U1 closes only when all eleven units have their required artifacts and checks, the release manifest commits exact schemas/vectors/codec/profile identities, every I/PA/Q obligation and C01–C24 case has an owner, and the U2 milestone plan is reviewable. Changes to one schema or vocabulary require rechecking affected dependents and examples before release. Preserve provisional and historical artifacts by version rather than silently changing their meaning.", "", "Actual Go/SQLite/native builds, current-token admission, crashes, concurrent duplicates, gateway buffering/session/cache/telemetry behavior and real provider/native cleanup remain U2–U4/U7 acceptance. Host model-result delivery/delegation remains U5. Real native/internal additions remain U6. Remote/multi-host, replicas, arbitrary delegation/failover, callbacks/sampling, execution control and automatic session migration remain unsupported until their own qualified contracts and smaller milestones exist.", "", "Later U2–U8 plans are not fixed by this contract outline. U1.11 writes U2's breakdown from the then-current evidence; each later stage receives its own objective, prerequisites, reuse choice, deliverable, validation, failure behavior and exit before work begins. No additional permission gate is created for work already authorized by the user.", ""]
    plan = "\n".join(lines)
    lines = ["# URCA U0-to-U1 traceability", "", "Status: all 26 architectural invariants, 14 planning-audit findings and ten qualification gates have concrete U1 contract owners and later runtime acceptance. Assignment closes the U0 planning obligation; it does not close their implementation or qualification gates. [The reconciled baseline](URCA_CONTRACT_BASELINE.json) is the structured source, and [the U1 plan](URCA_U1_MILESTONES.md) defines each unit.", "", "The immutable [architecture](URCA_v0.4_Architecture_and_Workflows.md), [plan audit](URCA_PLAN_AUDIT.md) and [original examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) retain their original evidence scope. The acceptance hooks below are requirements for future evidence, not claims that the runtime behavior passed.", ""]
    for prefix, title in [("I", "Architectural invariants"), ("PA", "Planning audit"), ("Q", "Qualification gates")]:
        lines += ["## " + title, "", "| Obligation | U1 owners | Runtime owners | Required acceptance |", "| --- | --- | --- | --- |"]
        for o in model["obligations"]:
            if o["id"].startswith(prefix):
                lines.append(f"| {o['id']} {o['label']} | {', '.join(o['u1'])} | {', '.join(o['runtime_owners'])} | {o['acceptance']} |")
        lines.append("")
    lines += ["## Historical acceptance cases", "", "All 24 original case meanings remain inputs. U1.10 expands them into the release corpus; its schema/reference checks do not prove actual provider dispatch counts. The historical counter concerns one synthetic observation boundary, not every network/native call or audit write.", "", "| Case | Scenario | Contract owners | Required outcome |", "| --- | --- | --- | --- |"]
    for c in model["legacy_cases"]:
        lines.append(f"| {c['id']} | {c['source_scenario']} | {', '.join(c['u1'])}; U1.10 corpus | {c['expected']} |")
    lines += ["", "## Reconciliation acceptance additions", "", "These twelve cases make the newly selected controls, quotas, original-ingress gates and durable-state gaps explicit. They are required future tests; none is runtime-qualified by this document.", "", "| Case | Scenario | Contract / runtime owners | Required outcome |", "| --- | --- | --- | --- |"]
    for c in model["additional_cases"]:
        lines.append(f"| {c['id']} | {c['scenario']} | {', '.join(c['u1'])}; {', '.join(c['runtime_owners'])} | {c['expected']} |")
    lines += ["", "## Remaining gaps and support limits", "", "| Gap | Status | U1 owners | Later owners / blocked acceptance | Required disposition |", "| --- | --- | --- | --- | --- |"]
    for g in model["gap_dispositions"]:
        lines.append(f"| {g['id']} {g['gap']} | {g['status'].replace('_', ' ')} | {', '.join(g['u1'])} | {', '.join(g['runtime_owners'])}: {'; '.join(g['blocks'])} | {g['resolution']} |")
    lines += ["", "Every gap is either a blocker of its named dependent acceptance or explicitly unsupported/deferred. None blocks starting the contract-only U1.1 unit. G10 blocks U1 closure and U2 runtime entry until the schemas, codec, corpus and U2 plan actually exist. Changing a deferred feature into supported behavior requires its owning contract and measured acceptance first.", ""]
    return {"URCA_U1_MILESTONES.md": plan, "URCA_U0_TRACEABILITY.md": "\n".join(lines)}


if __name__ == "__main__":
    model = json.loads((ROOT / "URCA_CONTRACT_BASELINE.json").read_text())
    documents = render(model)
    snapshot = ROOT / "integrations/urca/evidence/u05/initial-documents.json"
    if snapshot.exists():
        original = json.loads(snapshot.read_text())["documents"]
        for name in documents:
            path = ROOT / name
            if path.exists() and path.read_text() != original[name]:
                raise SystemExit("Refusing to overwrite changed execution document: " + name)
    for name, text in documents.items():
        (ROOT / name).write_text(text)
