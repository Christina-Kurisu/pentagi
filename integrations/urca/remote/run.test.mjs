import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { mkdtemp, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { run, resultValue, selectedEndpoint } from './run.mjs';

const sdk = process.env.R1_SDK_DIR ?? path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client');
const target = 'C:\\lab\\fixture.exe';
const hash = '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1';

async function provider(mode, action) {
    const directory = await mkdtemp(path.join(os.tmpdir(), 'r1-run-test-'));
    let opened = mode === 'existing';
    const calls = [];
    const tools = ['binary_session', 'open_binary', 'analyze_function', 'inspect_analysis_view', 'close_binary'];
    const server = createServer(async (request, response) => {
        if (request.method !== 'POST') { response.writeHead(405).end(); return; }
        const chunks = [];
        for await (const chunk of request) chunks.push(chunk);
        const message = JSON.parse(Buffer.concat(chunks).toString());
        if (message.id === undefined) { response.writeHead(202).end(); return; }
        let result;
        if (message.method === 'initialize') {
            result = { protocolVersion: '2025-11-25', capabilities: { tools: {} }, serverInfo: { name: 'rea', version: '7.1.0' } };
        } else if (message.method === 'tools/list') {
            result = { tools: tools.map((name) => ({ name, inputSchema: { type: 'object', properties: {}, additionalProperties: true } })) };
        } else {
            const name = message.params.name;
            calls.push(name);
            const identity = { path: target, sha256: mode === 'wrong-hash' ? '0'.repeat(64) : hash, format: 'pe', architecture: 'x86_64' };
            let value;
            if (name === 'binary_session') {
                value = { open: opened, cleanup_pending: false, analysis_provider_candidates: [{ provider: { id: 'ida' }, availability: { status: 'available', diagnostics: { mode: 'headless' } } }], ...(opened ? { ...identity, analysis_provider_binding: { provider: { id: 'ida' } } } : {}) };
                if (mode === 'changed-owner' && calls.includes('analyze_function')) value.sha256 = '1'.repeat(64);
            } else if (name === 'open_binary') {
                opened = true;
                value = identity;
            } else if (name === 'analyze_function') {
                value = { evidence_id: 'ev_test', normalized_result: { pseudocode: 'return a1 ^ 0x51A1u;' } };
            } else if (name === 'inspect_analysis_view') {
                value = { evidence_id: 'ev_view' };
            } else if (name === 'close_binary') {
                opened = false;
                value = null;
            } else throw new Error('Unexpected test call');
            result = { content: [], structuredContent: { result: value } };
            if (mode === 'analysis-error' && name === 'analyze_function') result = { isError: true, content: [{ type: 'text', text: 'provider failure' }] };
        }
        response.writeHead(200, { 'Content-Type': 'application/json' });
        response.end(JSON.stringify({ jsonrpc: '2.0', id: message.id, result }));
    });
    await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
    try {
        await action({ endpoint: `http://127.0.0.1:${server.address().port}/mcp`, target, output: path.join(directory, 'capture'), sdk }, calls);
    } finally {
        server.closeAllConnections();
        await new Promise((resolve) => server.close(resolve));
        await rm(directory, { recursive: true, force: true });
    }
}

test('run preserves the prescribed observation workflow and releases its own session', { timeout: 30000 }, async () => {
    await provider('success', async (options, calls) => {
        assert.equal((await run(options)).passed, true);
        assert.deepEqual(calls, ['binary_session', 'open_binary', 'binary_session', 'analyze_function', 'inspect_analysis_view', 'binary_session', 'close_binary', 'binary_session']);
    });
});

test('run refuses an existing user target without opening or closing it', { timeout: 30000 }, async () => {
    await provider('existing', async (options, calls) => {
        await assert.rejects(run(options), /another owner/);
        assert.deepEqual(calls, ['binary_session']);
    });
});

test('run rejects incorrect fixture bytes and releases the session it opened', { timeout: 30000 }, async () => {
    await provider('wrong-hash', async (options, calls) => {
        await assert.rejects(run(options), /does not match the owned fixture/);
        assert.deepEqual(calls, ['binary_session', 'open_binary', 'binary_session', 'close_binary', 'binary_session']);
    });
});

test('run retains a changed target without closing another owner state', { timeout: 30000 }, async () => {
    await provider('changed-owner', async (options, calls) => {
        await assert.rejects(run(options), /identity changed/);
        assert.equal(calls.includes('close_binary'), false);
        assert.equal(calls.filter((name) => name === 'open_binary').length, 1);
    });
});

test('run does not repeat a failed analysis and joins supported owned cleanup', { timeout: 30000 }, async () => {
    await provider('analysis-error', async (options, calls) => {
        await assert.rejects(run(options), /tool error/);
        assert.equal(calls.filter((name) => name === 'analyze_function').length, 1);
        assert.equal(calls.filter((name) => name === 'close_binary').length, 1);
    });
});

test('resultValue preserves canonical null and rejects reported errors', () => {
    assert.equal(resultValue({ structuredContent: { result: null } }), null);
    assert.throws(() => resultValue({ isError: true }), /tool error/);
});

test('selectedEndpoint confines the client to explicit canonical loopback routes', () => {
    assert.equal(selectedEndpoint('http://127.0.0.1:8765/mcp').port, '8765');
    for (const value of ['http://192.0.2.1:8765/mcp', 'http://localhost:8765/mcp', 'http://127.0.0.1:8765/mcp?x=1', 'http://127.0.0.1:8765/other']) assert.throws(() => selectedEndpoint(value));
});
