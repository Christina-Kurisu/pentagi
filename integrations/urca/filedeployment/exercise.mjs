import assert from 'node:assert/strict';
import { readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const [inputPath, outputPath] = process.argv.slice(2);
assert(inputPath && outputPath);
const selected = JSON.parse(await readFile(inputPath, 'utf8'));
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const { Client, StreamableHTTPClientTransport } = await import(pathToFileURL(path.join(root, 'integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client/dist/index.mjs')).href);
const token = (await readFile(selected.token_file, 'utf8')).trim();
const client = new Client({ name: 'r4-scoped-lifecycle-client', version: '1' });
try {
    await client.connect(new StreamableHTTPClientTransport(new URL(selected.endpoint), { requestInit: { headers: { Authorization: 'Bearer ' + token }, redirect: 'error' }, reconnectionOptions: { maxRetries: 0 } }), { timeout: 10000 });
    const catalog = await client.listTools();
    const identity = catalog.tools.find((tool) => tool.name === 'artifact_inspect')._meta.urca.capability;
    const request = { profile_id: 'urca-file-analysis-v1', intent_codec: 'urca-file-intent-v1', client_operation_key: selected.key, capability: identity, context: selected.context, arguments: { procedure: 'FixtureProbe' }, bounds: { operation_timeout_ms: 180000, max_inline_bytes: 16384 }, delivery: { wait_ms: 2000 } };
    const lookup = { context: selected.context, selector: { client_operation_key: selected.key } };
    const call = async (name, args) => {
        const reply = await client.callTool({ name, arguments: args }, { timeout: 10000 });
        if (reply.isError) return { error: JSON.parse(reply.content[0].text) };
        return reply.structuredContent;
    };
    let operation = await call(selected.lookup_only ? 'operation_get' : 'artifact_inspect', selected.lookup_only ? lookup : request);
    for (let attempt = 0; !operation.error && operation.phase !== 'terminal' && attempt < 180; attempt++) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
        operation = await call('operation_get', lookup);
    }
    assert(operation.error || operation.phase === 'terminal');
    await writeFile(outputPath, JSON.stringify({ operation, requested_key: selected.key, lookup_only: Boolean(selected.lookup_only) }, null, 2) + '\n', { flag: 'wx', mode: 0o600 });
} finally {
    await client.close();
}
