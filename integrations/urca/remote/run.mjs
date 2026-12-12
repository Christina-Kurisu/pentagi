import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';

export const fixtureSha256 = '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const selectedTools = ['binary_session', 'open_binary', 'analyze_function', 'inspect_analysis_view', 'close_binary'];
const digest = (value) => createHash('sha256').update(value).digest('hex');

export function selectedEndpoint(value) {
    const url = new URL(value);
    assert(url.protocol === 'http:' && url.hostname === '127.0.0.1' && url.port && url.pathname === '/mcp');
    assert(!url.search && !url.hash && !url.username && !url.password);
    assert(url.href === value, 'Select a canonical loopback MCP URL');
    return url;
}

export function resultValue(result) {
    assert(!result.isError, 'Provider returned a tool error; inspect retained response');
    const value = result.structuredContent;
    assert(value && typeof value === 'object', 'Structured provider result required');
    assert(!value.error, 'Provider refused the operation; inspect retained response');
    return Object.hasOwn(value, 'result') ? value.result : value;
}

export function fixtureTarget(value, target) {
    assert(value.sha256 === fixtureSha256, 'Selected file does not match the owned fixture');
    assert(value.path === target || value.caller_input_path === target, 'Provider changed the selected path');
    assert(value.format === 'pe' && value.architecture === 'x86_64', 'Expected the owned Windows x64 PE');
    return value;
}

export async function run(options) {
    const endpoint = selectedEndpoint(options.endpoint);
    assert(/^[A-Za-z]:\\[^\0]+\.exe$/i.test(options.target), 'Select the exact absolute Windows fixture path');
    const output = path.resolve(options.output);
    await mkdir(output, { mode: 0o700 });
    const sdk = path.resolve(options.sdk ?? path.join(root, 'integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client'));
    const sdkPackage = JSON.parse(await readFile(path.join(sdk, 'package.json'), 'utf8'));
    assert(sdkPackage.name === '@modelcontextprotocol/client' && sdkPackage.version === '2.4.0', 'Selected MCP client identity changed');
    const { Client, StreamableHTTPClientTransport } = await import(pathToFileURL(path.join(sdk, 'dist/index.mjs')).href);
    const client = new Client({ name: 'urca-r1-fixture-qualification', version: '1' });
    const transport = new StreamableHTTPClientTransport(endpoint, {
        requestInit: { redirect: 'error' },
        reconnectionOptions: { maxRetries: 0, initialReconnectionDelay: 1000, maxReconnectionDelay: 1000, reconnectionDelayGrowFactor: 1 },
    });
    const calls = [];
    let connected = false;
    let ownedTarget;
    let before;
    let failure;
    const save = async (name, value) => writeFile(path.join(output, name), JSON.stringify(value, null, 2) + '\n', { mode: 0o600, flag: 'wx' });
    const call = async (name, args, label, timeout = 180000) => {
        assert(selectedTools.includes(name));
        const started = performance.now();
        const record = { name, arguments: args, label, state: 'dispatched' };
        calls.push(record);
        await save(label + '-dispatch.json', record);
        const result = await client.callTool({ name, arguments: args }, { timeout });
        record.elapsed_ms = Math.round(performance.now() - started);
        record.state = 'response_received';
        record.response_sha256 = digest(JSON.stringify(result));
        await save(label + '.json', result);
        return resultValue(result);
    };
    try {
        await client.connect(transport, { timeout: 20000 });
        connected = true;
        const server = client.getServerVersion();
        assert(server?.name === 'rea' && server.version === '7.1.0', 'Selected REA server identity changed');
        const tools = [];
        let cursor;
        for (let page = 0; page < 16; page++) {
            const result = await client.listTools(cursor ? { cursor } : {}, { timeout: 20000 });
            tools.push(...result.tools);
            cursor = result.nextCursor;
            if (!cursor) break;
        }
        assert(!cursor, 'Catalog page budget exceeded');
        const selected = selectedTools.map((name) => {
            const found = tools.filter((tool) => tool.name === name);
            assert(found.length === 1, 'Required named tool missing or duplicated: ' + name);
            return found[0];
        });
        await save('selection.json', { server, endpoint: endpoint.href, target: options.target, expected_sha256: fixtureSha256, sdk_version: sdkPackage.version, selected_tools: selected });
        before = await call('binary_session', { detail: 'complete', refresh_candidates: false }, 'before', 60000);
        assert(before.open === false && before.cleanup_pending === false, 'Existing analysis or cleanup belongs to another owner');
        const candidate = before.analysis_provider_candidates.find((row) => row.provider.id === 'ida');
        assert(candidate?.availability.status === 'available' && candidate.availability.diagnostics.mode === 'headless', 'An available headless IDA provider is required');
        const opened = await call('open_binary', { path: options.target, provider_id: 'ida' }, 'open');
        assert(opened && typeof opened.path === 'string' && typeof opened.sha256 === 'string', 'Opened target identity unavailable; retain state for review');
        ownedTarget = { path: opened.path, sha256: opened.sha256 };
        fixtureTarget(opened, options.target);
        const status = await call('binary_session', { detail: 'complete', refresh_candidates: false }, 'opened', 60000);
        assert(status.open === true && status.analysis_provider_binding?.provider?.id === 'ida', 'IDA binding not established');
        const analysis = await call('analyze_function', { procedure: 'FixtureProbe', detail: 'complete' }, 'analysis');
        assert(analysis.evidence_id, 'Analysis must retain identified Evidence');
        await call('inspect_analysis_view', { source: { kind: 'retained-evidence', evidence_id: analysis.evidence_id }, view: { kind: 'summary' } }, 'retained-summary', 60000);
        await save('workflow.json', { analysis_completed: true, server, target: options.target, artifact_sha256: opened.sha256, analysis_evidence_id: analysis.evidence_id, expected_source_fact: 'FixtureProbe returns its argument XOR 0x51a1', target_execution_requested: false });
    } catch (error) {
        failure = error;
    } finally {
        if (connected && ownedTarget) {
            try {
                const status = await call('binary_session', { detail: 'complete', refresh_candidates: false }, 'before-cleanup', 60000);
                assert(status.open === true, 'Owned target state changed; automatic close refused');
                const identity = status.target ?? status;
                assert(identity.path === ownedTarget.path && identity.sha256 === ownedTarget.sha256, 'Owned target identity changed; automatic close refused');
                await call('close_binary', {}, 'close');
                const after = await call('binary_session', { detail: 'complete', refresh_candidates: false }, 'after', 60000);
                assert(after.open === false && after.cleanup_pending === false, 'Owned provider cleanup remains incomplete');
                await save('cleanup.json', { owned_target_released: true, target_execution_requested: false, debugger_control_requested: false, previous_open: before.open });
            } catch (error) {
                failure ??= error;
                await save('cleanup.json', { owned_target_released: false, reason: error.message, private_state_retained: true });
            }
        }
        if (connected) await client.close();
        await save('calls.json', calls);
    }
    if (failure) throw failure;
    return { passed: true, output };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
    const { values } = parseArgs({ options: { endpoint: { type: 'string' }, target: { type: 'string' }, output: { type: 'string' }, sdk: { type: 'string' } } });
    try {
        assert(values.endpoint && values.target && values.output, 'Select endpoint, exact fixture target and new private output directory');
        console.log(JSON.stringify(await run(values)));
    } catch (error) {
        console.error('R1 qualification stopped:', error.message);
        process.exitCode = 1;
    }
}
