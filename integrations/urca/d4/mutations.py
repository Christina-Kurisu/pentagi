"""Run isolated fixture faults with no writes to the checked-out Go sources."""
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
facts = "TestService_Submit_RejectsMissingOrForeignFacts"
observation = "TestOperations_Submit_RejectsUnrelatedProviderFactsWithoutFallback"
cases = [
    ("capabilities/functionanalysis/provider", "if missing || foreign", "if !missing && foreign", "fileanalysis", facts + "/missing", "invalid facts accepted"),
    ("capabilities/functionanalysis/provider", "if missing || foreign", "if missing && foreign", "fileanalysis", facts + "/foreign", "invalid facts accepted"),
    ("capabilities/functionanalysis/provider", "ValidateResult(reply.Facts) != nil", "false", "fileanalysis", facts + "/incomplete", "invalid facts accepted"),
    ("adapters/registration/registration", 'return result, fmt.Errorf("provider_result_invalid")', 'return result, fmt.Errorf("unavailable")', "adapters/registration", "TestRegistration_Observe_RejectsMissingProducer", "missing producer accepted"),
    ("application/operations", '!domain.Equal(result.Facts["context"], op["context"])', "false", "application", observation + "/context", "unrelated facts accepted"),
    ("application/operations", 'domain.Map(result.Facts, "source")["realization_ref"] != dispatch["realization_ref"]', "false", "application", observation + "/source", "unrelated facts accepted"),
    ("application/operations", '!domain.Equal(native[key], identity[key])', "false", "application", observation + "/space", "unrelated facts accepted"),
    ("application/operations", '!domain.Equal(q.Effects, op["declared_effects"])', 'false', "application", "TestOperations_Submit_RefusesChangedEffectsBeforeDispatch", "changed effects dispatched"),
    ("fileanalysis/deployment_test", " || !domain.Equal(catalog.Tools[0].InputSchema, expected)", " || expected == nil", "fileanalysis", "TestDeployment_Open_UsesRegisteredMCPProviderAndRetainsCanonicalHistory/schema-drift", "unqualified invocation"),
    ("fileanalysis/deployment_test", ' || session.InitializeResult().ServerInfo.Version != "1"', "", "fileanalysis", "TestDeployment_Open_UsesRegisteredMCPProviderAndRetainsCanonicalHistory/version-drift", "unqualified invocation"),
]
for source, before, after, package, test, reason in cases:
    with tempfile.TemporaryDirectory() as tmp:
        module = Path(tmp) / "urca"
        shutil.copytree(ROOT / "urca", module)
        path = module / ("internal/" + source + ".go")
        body = path.read_text()
        if body.count(before) != 1:
            raise ValueError(before)
        path.write_text(body.replace(before, after))
        run = subprocess.run(["go", "test", "-race", "-count=1", "-timeout=35s", "./internal/" + package, "-run", "^" + test.replace("/", "$/^") + "$"], cwd=module, timeout=60, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        if run.returncode != 1 or "--- FAIL: " + test + " (" not in run.stdout or reason not in run.stdout:
            raise RuntimeError(run.stdout[:1300])
        print("Detected", source, test, reason, flush=True)
