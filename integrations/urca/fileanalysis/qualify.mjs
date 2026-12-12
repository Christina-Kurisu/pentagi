import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';

const { values } = parseArgs({ options: { endpoint: { type: 'string' }, config: { type: 'string' }, 'token-file': { type: 'string' }, output: { type: 'string' }, retained: { type: 'boolean', default: false }, sdk: { type: 'string' } } });
assert(values.endpoint && values.config && values['token-file'] && values.output);
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const sdk = values.sdk ?? path.join(root, 'integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client');
const { Client, StreamableHTTPClientTransport } = await import(pathToFileURL(path.join(sdk, 'dist/index.mjs')).href);
const config = JSON.parse(await readFile(values.config, 'utf8'));
const token = (await readFile(values['token-file'], 'utf8')).trim();
const output = path.resolve(values.output);
await mkdir(output, { mode: 0o700 });
const save = async (name, value) => writeFile(path.join(output, name), JSON.stringify(value, null, 2) + '\n', { flag: 'wx', mode: 0o600 });
const sha = (raw) => createHash('sha256').update(raw).digest('hex');
const client = new Client({ name: 'urca-generic-file-client', version: '1' });
const transport = new StreamableHTTPClientTransport(new URL(values.endpoint), { requestInit: { headers: { Authorization: 'Bearer ' + token }, redirect: 'error' }, reconnectionOptions: { maxRetries: 0 } });
const calls = [];
let operation;
try {
    await client.connect(transport, { timeout: 10000 });
    const catalog = await client.listTools();
    assert.deepEqual(catalog.tools.map((t) => t.name).sort(), ['artifact_inspect', 'evidence_read', 'operation_get']);
    const tool = catalog.tools.find((t) => t.name === 'artifact_inspect');
    assert.equal(tool._meta.urca.profile_id, 'urca-file-analysis-v1');
    await save('catalog.json', catalog);
    const request = { profile_id: 'urca-file-analysis-v1', intent_codec: 'urca-file-intent-v1', client_operation_key: 'r2-fixture-analysis-1', capability: tool._meta.urca.capability, context: config.context, arguments: { procedure: 'FixtureProbe' }, bounds: { operation_timeout_ms: 180000, max_inline_bytes: 16384 }, delivery: { wait_ms: 20000 } };
    await save('request.json', request);
    const call = async (name, args, label, expectError = false) => {
        const result = await client.callTool({ name, arguments: args }, { timeout: 25000 });
        await save(label + '.json', result);
        calls.push({ name, arguments: args, label, sdk_result_sha256: sha(JSON.stringify(result)) });
        assert.equal(Boolean(result.isError), expectError);
        if (expectError) return JSON.parse(result.content[0].text);
        assert(result.structuredContent);
        return result.structuredContent;
    };
    const lookup = { context: config.context, selector: { client_operation_key: request.client_operation_key } };
    operation = values.retained ? await call('operation_get', lookup, 'initial') : await call('artifact_inspect', request, 'initial');
    for (let i = 0; operation.phase !== 'terminal' && i < 180; i++) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
        operation = await call('operation_get', lookup, 'poll-' + i);
    }
    assert.equal(operation.phase, 'terminal');
    assert.equal(operation.outcomes.execution, 'completed');
    assert.equal(operation.outcomes.semantic, 'succeeded');
    assert.equal(operation.outcomes.retention, 'saved');
    assert.equal(operation.cleanup, 'confirmed');
    assert.equal(operation.quarantined, false);
    assert.equal(operation.result.artifact_sha256, '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1');
    assert.match(operation.result.pseudocode, /return\s+a1\s*\^\s*0x51A1u\s*;/);
    assert.equal(operation.result.relationship_coverage.status, 'unknown');
    const chunks = [];
    let offset = 0;
    const digest = operation.evidence_ref.slice(3);
    for (let page = 0; page < 128; page++) {
        const part = await call('evidence_read', { context: config.context, evidence_ref: operation.evidence_ref, offset, limit: 16384, expected_sha256: digest }, 'evidence-' + page);
        assert.equal(part.offset, offset);
        assert.equal(part.sha256, digest);
        const raw = Buffer.from(part.data_base64, 'base64');
        chunks.push(raw);
        offset += raw.length;
        if (part.next_offset === null) { assert.equal(offset, part.total_bytes); break; }
        assert.equal(part.next_offset, offset);
    }
    const representation = Buffer.concat(chunks);
    assert.equal(sha(representation), digest);
    const evidence = JSON.parse(representation);
    const source = Buffer.from(evidence.source_base64, 'base64');
    assert.equal(sha(source), evidence.source_sha256);
    assert.equal(source.length, evidence.source_bytes);
    const original = JSON.parse(source);
    assert.equal(original.records.length, 2);
    assert.equal(original.records[0].tool, 'analyze_function');
    assert.equal(original.records[0].sdk_result.structuredContent.evidence_id, operation.result.source_evidence_id);
    assert.equal(original.records[0].sdk_result.structuredContent.subject.identity.sha256, operation.result.artifact_sha256);
    assert.match(original.records[0].sdk_result.structuredContent.raw_result.metadata_before.input_path, /\\rea-ida-/);
    assert.equal(original.records[1].tool, 'inspect_analysis_view');
    assert.deepEqual(original.lifecycle_projections.map((row) => row.tool), ['binary_session', 'open_binary', 'binary_session', 'binary_session', 'close_binary', 'binary_session']);
    assert.equal(original.lifecycle_projections[0].projection.open, false);
    assert.equal(original.lifecycle_projections[3].projection.sha256, config.sha256);
    assert.equal(original.lifecycle_projections[4].projection.result, null);
    assert.equal(original.lifecycle_projections[5].projection.open, false);
    assert.equal(original.lifecycle_projections[5].projection.cleanup_pending, false);
    assert.equal(original.cleanup, 'confirmed');
    await save('representation.json', evidence);
    const duplicate = await call('artifact_inspect', { ...request, delivery: { wait_ms: 0 } }, 'duplicate');
    assert.equal(duplicate.operation_ref, operation.operation_ref);
    assert.equal(duplicate.evidence_ref, operation.evidence_ref);
    const conflict = await call('artifact_inspect', { ...request, arguments: { procedure: 'OtherFunction' } }, 'conflict', true);
    assert.equal(conflict.code, 'intent_conflict');
    const denial = await call('operation_get', { ...lookup, context: { ...config.context, artifact_ref: 'another-artifact' } }, 'wrong-context', true);
    assert.equal(denial.code, 'stale_context');
    const badDigest = await call('evidence_read', { context: config.context, evidence_ref: operation.evidence_ref, offset: 0, limit: 100, expected_sha256: 'a'.repeat(64) }, 'wrong-digest', true);
    assert.equal(badDigest.code, 'digest_mismatch');
    await save('acceptance.json', { passed: true, retained_after_restart: values.retained, profile_id: 'urca-file-analysis-v1', operation_ref: operation.operation_ref, evidence_ref: operation.evidence_ref, source_evidence_id: operation.result.source_evidence_id, artifact_sha256: operation.result.artifact_sha256, verified_fact: '32-bit argument XOR 0x51a1', cleanup: operation.cleanup, provider_instance: operation.result.provider_instance, canonical_evidence_bytes: representation.length, source_bytes: source.length, duplicate_same_operation: true, conflict_refused: true, wrong_context_refused: true, wrong_digest_refused: true });
    console.log(JSON.stringify({ passed: true, output, operation_ref: operation.operation_ref, retained: values.retained }));
} finally {
    await save('calls.json', calls);
    await client.close();
}
