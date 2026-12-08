import { Button } from '@/components/ui/button';
import { useMCP } from '@/providers/mcp-provider';

export default function FlowMCP() {
    const { act, error, loadResult, pending, refresh, resetDelivery, result, state, uncertainDelivery } = useMCP();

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
            {error && <p role="alert">{error}</p>}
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
                        The investigation checks a synthetic fixture and retains its untrusted report. Halt blocks
                        further MCP requests; it does not confirm that remote work stopped.
                    </p>
                    {uncertainDelivery && (
                        <Button
                            disabled={pending.size > 0 || state.running || state.readiness !== 'mock_ready'}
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
                                state.disclosure !== 'local_mock'
                            }
                            onClick={() => void act('prepare')}
                            variant="outline"
                        >
                            Prepare mock
                        </Button>
                        <Button
                            disabled={state.readiness !== 'mock_ready' || pending.size > 0 || state.running}
                            onClick={() => void act('run')}
                        >
                            Run mock step
                        </Button>
                        <Button
                            disabled={state.readiness !== 'mock_ready' || pending.size > 0 || state.running}
                            onClick={() => void act('investigate')}
                        >
                            Run mock investigation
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
                    {result !== null && (
                        <div>
                            <h3 className="font-semibold">Untrusted retained observation and report</h3>
                            <pre className="max-h-96 overflow-auto rounded border p-3 break-all whitespace-pre-wrap">
                                {result}
                            </pre>
                        </div>
                    )}
                </>
            )}
        </section>
    );
}
