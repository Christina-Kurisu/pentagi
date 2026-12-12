import { Button } from '@/components/ui/button';
import { useMCP } from '@/providers/mcp-provider';

import FlowMCPRequests from './flow-mcp-requests';

export default function FlowMCP() {
    const { act, error, loadResult, pending, refresh, resetDelivery, state, uncertainDelivery } = useMCP();

    const lab = state?.disclosure === 'rea_lab';
    const rea = state?.disclosure === 'rea_mock' || lab;
    const ready = state?.readiness === (lab ? 'rea_lab_ready' : rea ? 'rea_mock_ready' : 'mock_ready');

    return (
        <section
            aria-label="MCP workspace"
            className="space-y-4 p-2"
        >
            <div className="flex items-center justify-between">
                <h2 className="font-semibold">MCP workspace</h2>
                <Button
                    onClick={() => void refresh()}
                    variant="outline"
                >
                    Refresh
                </Button>
            </div>
            <FlowMCPRequests />
            {!state && !error && <p>Loading MCP status…</p>}
            {state && !state.enabled && <p>MCP is disabled. Existing tools remain available.</p>}
            {state?.enabled && (
                <>
                    <p>
                        Readiness: <strong>{state.readiness}</strong>
                    </p>
                    <p>
                        Workspace: {state.workspace_id ?? 'Unbound'} · Instance: {state.instance_id ?? 'Unknown'} ·
                        Generation: {state.generation}
                    </p>
                    <p>
                        Native readiness: {state.native_readiness}. Remote cancellation: {state.native_cancellation}.
                    </p>
                    <p>
                        Cleanup required: {state.cleanup_required ? 'Yes' : 'No'} · Unknown work:{' '}
                        {state.unknown_work ? 'Yes' : 'No'} · Local close complete:{' '}
                        {state.local_close_done ? 'Yes' : 'No'}
                    </p>
                    <p>
                        {lab
                            ? 'This operator-triggered investigation reads the real x64dbg lab through direct QEMU TCP forwarding. The connection is unencrypted; native identity and inventory completeness remain unverified.'
                            : rea
                              ? 'The REA lab reads the operator-selected mock endpoint and retains original Evidence and sources. Native identity and inventory completeness remain unverified.'
                              : 'The investigation checks a synthetic fixture and retains its untrusted report.'}{' '}
                        Halt blocks further MCP requests; it does not confirm that remote work stopped.
                    </p>
                    {uncertainDelivery && (
                        <Button
                            disabled={pending.size > 0 || state.running || !ready}
                            onClick={resetDelivery}
                            variant="outline"
                        >
                            Start new observation
                        </Button>
                    )}
                    <div className="flex flex-wrap gap-2">
                        <Button
                            disabled={
                                !state.bound ||
                                state.halt_requested ||
                                pending.size > 0 ||
                                state.running ||
                                (state.disclosure !== 'local_mock' && !rea)
                            }
                            onClick={() => void act('prepare')}
                            variant="outline"
                        >
                            {lab ? 'Prepare real x64dbg lab' : rea ? 'Prepare REA lab' : 'Prepare mock'}
                        </Button>
                        <Button
                            disabled={!ready || pending.size > 0 || state.running}
                            onClick={() => void act('run')}
                        >
                            {rea ? 'Observe debugger status' : 'Run mock step'}
                        </Button>
                        <Button
                            disabled={!ready || pending.size > 0 || state.running}
                            onClick={() => void act('investigate')}
                        >
                            {lab
                                ? 'Investigate loaded modules'
                                : rea
                                  ? 'Investigate mock modules'
                                  : 'Run mock investigation'}
                        </Button>
                        <Button
                            disabled={!state.bound || state.halt_requested || pending.has('halt')}
                            onClick={() => void act('halt')}
                            variant="destructive"
                        >
                            Halt MCP
                        </Button>
                        <Button
                            disabled={
                                !state.halt_requested || !state.local_close_done || pending.size > 0 || state.running
                            }
                            onClick={() => void act('reconcile')}
                            variant="outline"
                        >
                            Reconcile logs
                        </Button>
                    </div>
                    {state.bound && !state.storage_available && (
                        <p role="alert">MCP storage is unavailable. No new work is permitted.</p>
                    )}
                    {state.history_truncated && <p>Showing the latest 100 of {state.total_invocations} invocations.</p>}
                    <ul className="space-y-3">
                        {state.log_states.map((invocation) => (
                            <li
                                className="rounded border p-3 break-all"
                                key={invocation.call_id}
                            >
                                <p>
                                    {invocation.model_name} · {invocation.call_id}
                                </p>
                                <p>
                                    Delivery: {invocation.outcome} · Meaning: {invocation.semantic} · Native log:{' '}
                                    {invocation.native_log}
                                </p>
                                <p>
                                    Generation: {invocation.generation} · Tool call: {invocation.toolcall_id}
                                </p>
                                {!invocation.result_retained && <p>Result not retained.</p>}
                                {invocation.result_retained && (
                                    <Button
                                        onClick={() => void loadResult(invocation)}
                                        size="sm"
                                        variant="outline"
                                    >
                                        View retained result
                                    </Button>
                                )}
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </section>
    );
}
