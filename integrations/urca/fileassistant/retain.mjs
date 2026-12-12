import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';

const { values } = parseArgs({ options: { root: { type: 'string' }, output: { type: 'string' } } });
assert(values.root && values.output);
const root = path.resolve(values.root);
const output = path.resolve(values.output);
const project = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const { Client, StreamableHTTPClientTransport } = await import(pathToFileURL(path.join(project, 'integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client/dist/index.mjs')).href);
const config = JSON.parse(await readFile(path.join(root, 'provider.json'), 'utf8'));
const lab = JSON.parse(await readFile(path.join(root, 'lab.json'), 'utf8'));
const first = JSON.parse(await readFile(path.join(root, 'browser/first-turn.json'), 'utf8'));
const step = first.turns[0].steps[0];
const token = (await readFile(path.join(root, 'domain-token'), 'utf8')).trim();
await mkdir(output, { mode: 0o700 });
const save = async (name, value) => writeFile(path.join(output, name), JSON.stringify(value, null, 2) + '\n', { flag: 'wx', mode: 0o600 });
const sha = (raw) => createHash('sha256').update(raw).digest('hex');
const calls = [];
const client = new Client({ name: 'r3-retained-generic-client', version: '1' });
try {
    await client.connect(new StreamableHTTPClientTransport(new URL(lab.gateway), { requestInit: { headers: { Authorization: 'Bearer ' + token }, redirect: 'error' }, reconnectionOptions: { maxRetries: 0 } }), { timeout: 10000 });
    const call = async (name, args, label) => {
        assert(['operation_get', 'evidence_read'].includes(name));
        const result = await client.callTool({ name, arguments: args }, { timeout: 10000 });
        assert(!result.isError && result.structuredContent);
        await save(label + '.json', result);
        calls.push({ name, arguments: args, label, sdk_result_sha256: sha(JSON.stringify(result)) });
        return result.structuredContent;
    };
    const operation = await call('operation_get', { context: config.context, selector: { client_operation_key: step.key } }, 'operation');
    assert.equal(operation.operation_ref, step.operation.operation_ref);
    assert.equal(operation.evidence_ref, step.operation.evidence_ref);
    const digest = operation.evidence_ref.slice(3);
    const chunks = [];
    let offset = 0;
    for (let page = 0; page < 128; page++) {
        const part = await call('evidence_read', { context: config.context, evidence_ref: operation.evidence_ref, expected_sha256: digest, offset, limit: 16384 }, 'page-' + page);
        assert.equal(part.offset, offset);
        assert.equal(part.sha256, digest);
        const bytes = Buffer.from(part.data_base64, 'base64');
        chunks.push(bytes);
        offset += bytes.length;
        if (part.next_offset === null) { assert.equal(part.total_bytes, offset); break; }
        assert.equal(part.next_offset, offset);
    }
    const representation = Buffer.concat(chunks);
    assert.equal(sha(representation), digest);
    const container = JSON.parse(representation);
    const original = Buffer.from(container.source_base64, 'base64');
    assert.equal(sha(original), container.source_sha256);
    assert.equal(original.length, container.source_bytes);
    const source = JSON.parse(original);
    const analysis = source.records[0].sdk_result.structuredContent;
    assert.equal(analysis.evidence_id, operation.result.source_evidence_id);
    assert.equal(analysis.subject.identity.sha256, config.sha256);
    assert.match(analysis.normalized_result.pseudocode, /return\s+a1\s*\^\s*0x51A1u\s*;/);
    assert.equal(source.cleanup, 'confirmed');
    await save('representation.json', container);
    await save('acceptance.json', { passed: true, retained_reads_only: true, operation_ref: operation.operation_ref, evidence_ref: operation.evidence_ref, source_evidence_id: analysis.evidence_id, representation_bytes: representation.length, source_bytes: original.length, analysis_submissions: 0 });
    console.log('Actual browser operation and original provider evidence read through the gateway without analysis');
} finally {
    await save('calls.json', calls);
    await client.close();
}
