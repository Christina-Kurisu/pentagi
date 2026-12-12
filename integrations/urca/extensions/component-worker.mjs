import { constants } from 'node:fs';
import { open } from 'node:fs/promises';
import { isAbsolute } from 'node:path';
import { pathToFileURL } from 'node:url';
import { createInterface } from 'node:readline';
import { isDeepStrictEqual } from 'node:util';

const MAXIMUM = 1048576;
async function privateBytes(path, maximum) {
    if (!isAbsolute(path)) throw new Error('private_path');
    const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
    try {
        const st = await file.stat();
        if (!st.isFile() || st.uid !== process.getuid() || (st.mode & 0o077) || st.size > maximum) throw new Error('private_file');
        return await file.readFile();
    } finally { await file.close(); }
}
const emit = (value) => { const raw = JSON.stringify(value); if (Buffer.byteLength(raw) > MAXIMUM) throw new Error('reply_budget'); process.stdout.write(raw + '\n'); };
let port;
let service;
const lifetime = new AbortController();
const close = async () => { lifetime.abort(); await port?.close(); };
process.once('SIGTERM', () => { void close().finally(() => process.exit(0)); });
process.once('SIGINT', () => { void close().finally(() => process.exit(0)); });
try {
    if (process.argv.length !== 4 || process.argv[2] !== '--config') throw new Error('selection');
    const config = JSON.parse((await privateBytes(process.argv[3], 16384)).toString('utf8'));
    if (config.version !== 1 || config.profile !== 'urca-rea-component-v1' || config.acknowledge_plaintext_lab !== true || !/^http:\/\/127\.0\.0\.1:[1-9][0-9]{0,4}\/$/.test(config.endpoint) || !isAbsolute(config.runtime_root)) throw new Error('profile');
    const load = (relative) => import(pathToFileURL(config.runtime_root + '/dist/' + relative).href);
    const [{ X64dbgObservationAdapter }, { DebuggerObservationService }, { jsonParts }] = await Promise.all([load('providers/x64dbg/X64dbgObservationAdapter.js'), load('application/DebuggerObservationService.js'), load('domain/jsonSerialization.js')]);
    const token = (await privateBytes(config.credential_file, 4096)).toString('utf8').replace(/\r?\n$/, '');
    port = new X64dbgObservationAdapter({ endpoint: config.endpoint, token, expectedPid: config.expected_pid, timeoutMs: 5000 });
    const connected = await port.connect(lifetime.signal);
    if (!connected.ok) throw new Error('native_handshake');
    service = new DebuggerObservationService(port, { id: 'x64dbg', name: 'x64dbg MCP observation', version: '1.9' });
    emit({ protocol: 'urca-component-v1', ready: true, component: 'REA.DebuggerObservationService', version: '7.0.0', native_identity: 'unverified' });
    let count = 0;
    for await (const line of createInterface({ input: process.stdin, crlfDelay: Infinity })) {
        if (Buffer.byteLength(line) > 16384 || ++count > 64) throw new Error('request_budget');
        const request = JSON.parse(line);
        if (request.protocol !== 'urca-component-v1' || typeof request.id !== 'string' || !isDeepStrictEqual(request.context, config.context) || !['runtime_status_observe', 'runtime_modules_observe'].includes(request.alias) || Object.keys(request).sort().join(',') !== 'alias,context,id,protocol') throw new Error('request');
        const result = request.alias === 'runtime_status_observe' ? await service.status(lifetime.signal) : await service.modules(lifetime.signal);
        if (!result.ok) {
            const retained = result.error.partialObservation;
            emit({ protocol: 'urca-component-v1', id: request.id, execution: 'unknown', reason: 'component_observation_failed', diagnostics: result.error.diagnostics ?? null, partial: retained ?? null });
            break;
        }
        const parent = result.value;
        const records = [parent, ...parent.evidence_links.map((id) => { const value = service.evidence(id); if (!value) throw new Error('source_closure'); return value; })];
        const serialized = records.map((record) => [...jsonParts(record)].join(''));
        if (serialized.some((raw) => Buffer.byteLength(raw) > 262144)) throw new Error('record_budget');
        emit({ protocol: 'urca-component-v1', id: request.id, execution: 'completed', parent_evidence_id: parent.evidence_id, records: serialized });
    }
} catch {
    process.stderr.write('Component worker refused startup or failed; inspect the private attempt record.\n');
    process.exitCode = 1;
} finally { await close().catch(() => { process.exitCode = 1; }); }
