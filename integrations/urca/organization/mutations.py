"""Run provider organization faults sequentially in bounded disposable copies."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/organization'
GO = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
spec = importlib.util.spec_from_file_location('bounded_runner', ROOT / 'integrations/urca/filedeployment/mutations.py')
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)
ENV = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/urca/.local/go-mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache'), 'GOMEMLIMIT': '256MiB'}
FAULTS = [
 ('duplicate registration','providers/registry.go','; exists {','; exists && false {','TestRegistry_New_'),
 ('unsupported provider','providers/registry.go','fmt.Errorf("provider_unsupported")','fmt.Errorf("provider_required")','TestRegistry_Function_'),
 ('unsupported capability profile','fileanalysis/deployment.go','deployment.Profile != ProfileID {','deployment.Profile != ProfileID && false {','TestDeployment_Open_Uses'),
 ('normalized result validation','capabilities/functionanalysis/provider.go','reply.Facts != nil && ValidateResult(reply.Facts) != nil','reply.Facts != nil && false','TestDeployment_Open_Uses'),
 ('result schema','capabilities/functionanalysis/provider.go','resultContract.Validate(value) != nil','false','TestProvider_ValidateResult_'),
 ('immutable intent codec','capabilities/functionanalysis/intent.go','URCA-FILE-INTENT\\x00v1\\x00','URCA-FILE-INTENT\\x00v2\\x00','TestIntent_Normalize_Preserves'),
 ('sealed binding','core/service.go','old != nil && !domain.Equal(old, current)','old != nil && false','TestDeployment_Open_Uses'),
 ('common owner binding','core/types.go','b.Sealed != nil && (','false && (','TestTypes_BindingValidate_'),
 ('unknown configuration fields','core/types.go','decoder.DisallowUnknownFields()','_ = decoder','TestTypes_DecodeConfig_'),
 ('owner authorization','core/service.go','owner != s.binding.Owner {','owner != s.binding.Owner && false {','TestService_Submit_Fences'),
 ('dispatch fence','core/execution.go','op["phase"] = "fenced"','op["phase"] = "pending"','TestService_Submit_Fences'),
 ('retention outcome','core/execution.go','out["retention"] = "failed"','out["retention"] = "saved"','TestService_Submit_RetainsKnown'),
 ('cleanup outcome validation','core/execution.go','reply.Cleanup != "confirmed" && reply.Cleanup != "not_applicable" && reply.Cleanup != "unverified"','false','TestService_Submit_RejectsInvalid'),
 ('history admission','core/history.go','s.readOnly = true','s.readOnly = false','TestHistory_OpenHistory_'),
 ('native effect policy','providers/rea/config.go','!c.AllowAnalysisProcess || !c.AllowAnalysisWorkspace','false','TestConfig_ParseSettings_'),
 ('native selected schema','providers/rea/adapter.go','!bytes.Equal(domain.JSON(schema), domain.JSON(tool.InputSchema))','bytes.Equal(domain.JSON(schema), domain.JSON(tool.InputSchema)) && false','TestREA_Inspect_'),
 ('prior operation continuity','core/query.go','result := domain.Copy(op)','result := domain.Copy(op); result["error"] = "altered"','TestDeployment_Open_RetainsReleased'),
 ('prior evidence paging','core/query.go','if end < len(raw) {','if false {','TestDeployment_Open_RetainsReleased'),
 ('native artifact binding','providers/rea/adapter.go','artifact: artifact','artifact: "wrong-artifact"','TestREA_Inspect_'),
 ('native cleanup ownership','providers/rea/adapter.go',' && a.headless(state)','','TestREA_Inspect_'),
]


def check():
    rows = []
    for name, filename, before, after, test in FAULTS:
        with tempfile.TemporaryDirectory(prefix='urca-organization-fault-') as directory:
            case = Path(directory)
            shutil.copytree(ROOT / 'urca', case / 'urca', ignore=shutil.ignore_patterns('bin', '.local'))
            for fixture in ['integrations/urca/evidence/r1/actual/analysis.json', 'integrations/urca/evidence/r2/initial/request.json']:
                destination = case / fixture
                destination.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(ROOT / fixture, destination)
            path = case / 'urca/internal' / filename
            source = path.read_text()
            assert before in source, name
            path.write_text(source.replace(before, after))
            env = ENV
            if test == 'TestDeployment_Open_RetainsReleased':
                env = {**ENV, 'URCA_PREDECESSOR_FILE_BINARY': str(ROOT / 'integrations/urca/.local/r4-provider-release-v2/bin/urcafile')}
            output, code = runner.execute([str(GO), 'test', '-count=1', '-timeout=20s', '-run', test, './internal/fileanalysis', './internal/core', './internal/capabilities/functionanalysis', './internal/providers', './internal/providers/rea'], case / 'urca', env)
            assert code != 0 and '--- FAIL: '+test in output and '[build failed]' not in output and 'panic:' not in output, (name, output[-3000:])
            rows.append({'fault': name, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    return {'passed': True, 'faults': rows, 'disposable_copies_only': True, 'per_process_address_space_bytes': 4*1024**3, 'per_process_cpu_seconds': 40, 'per_process_wall_seconds': 50}


if __name__ == '__main__':
    (BASE / 'mutations.json').write_text(json.dumps(check(), indent=2)+'\n')
