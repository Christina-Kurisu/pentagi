import { useCallback, useEffect, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

import { Button } from '@/components/ui/button';
import FlowAssistantMessages from '@/features/flows/messages/flow-assistant-messages';
import { api, unwrapApiResponse } from '@/lib/axios';
import { useFlow } from '@/providers/flow-provider';

import ManualResearch from './manual-research';

interface Conversation {
    artifact?: string;
    binding: string;
    id: string;
    model: string;
    profile_id?: string;
    provider?: string;
    revision: string;
    turns: Turn[];
}
interface Status {
    artifact?: string;
    binding?: string;
    enabled: boolean;
    manual?: boolean;
    model?: string;
    procedure?: string;
    profile_id?: string;
    provider?: string;
    ready: boolean;
}
interface Step {
    delivery?: {
        cleanup?: string;
        evidence_ref?: string;
        operation_ref?: string;
        outcomes?: { execution?: string; retention?: string; semantic?: string };
    };
    error?: string;
    id: string;
    state: string;
    tool: string;
}
interface Turn {
    answer: string;
    cancel_requested: boolean;
    error?: string;
    id: string;
    input: string;
    key: string;
    state: string;
    steps: Step[];
}
const active = (turn: Turn) => turn.state === 'queued' || turn.state === 'running';

export default function FlowURCAAssistant({ className }: { className?: string }) {
    const { flowId } = useFlow();
    const [status, setStatus] = useState<Status>();
    const [target, setTarget] = useState(() => sessionStorage.getItem(`assistant-target:${flowId}`) ?? 'existing');
    useEffect(() => {
        let stopped = false;

        const read = async () => {
            try {
                const value = unwrapApiResponse(await api.get<Status>(`/flows/${flowId}/urca`));

                if (!stopped) {
                    setStatus(value);
                }
            } catch {
                if (!stopped) {
                    setStatus(undefined);
                }
            }
        };

        if (flowId) {
            void read();
        }

        const timer = setInterval(() => {
            if (flowId) {
                void read();
            }
        }, 5000);

        return () => {
            stopped = true;
            clearInterval(timer);
        };
    }, [flowId]);

    if (!flowId || !status?.enabled) {
        return <FlowAssistantMessages className={className} />;
    }

    return (
        <div className="flex h-full flex-col gap-3">
            <label>
                Assistant mode{' '}
                <select
                    aria-label="Assistant mode"
                    className="bg-background rounded border p-2"
                    onChange={(event) => {
                        setTarget(event.target.value);
                        sessionStorage.setItem(`assistant-target:${flowId}`, event.target.value);
                    }}
                    value={target}
                >
                    <option value="existing">Existing assistant</option>
                    <option value="urca">{status.manual ? 'Manual research' : 'URCA research'}</option>
                </select>
            </label>
            {target === 'urca' && status.manual ? (
                <ManualResearch
                    flowId={flowId}
                    key={flowId}
                />
            ) : target === 'urca' ? (
                <ResearchConversation
                    flowId={flowId}
                    key={flowId}
                    status={status}
                />
            ) : (
                <FlowAssistantMessages className={className} />
            )}
        </div>
    );
}

export function ResearchConversation({ flowId, status }: { flowId: string; status: Status }) {
    const root = `/flows/${flowId}/urca/conversations`;
    const storageKey = `urca-conversation:${flowId}`;
    const [conversations, setConversations] = useState<Conversation[]>([]);
    const [selected, setSelected] = useState(() => sessionStorage.getItem(storageKey) ?? '');
    const [conversation, setConversation] = useState<Conversation>();
    const [message, setMessage] = useState('');
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);
    const mounted = useRef(true);
    const pendingKey = `${storageKey}:pending:${selected}`;
    const pending = sessionStorage.getItem(pendingKey);
    const running = conversation?.turns.find(active);
    const current = status.ready && conversation?.binding === status.binding;
    const refresh = useCallback(async () => {
        const list = unwrapApiResponse(await api.get<Conversation[]>(root));

        if (!mounted.current) {
            return;
        }

        setConversations(list);

        if (selected) {
            const value = unwrapApiResponse(await api.get<Conversation>(`${root}/${selected}`));

            if (!mounted.current) {
                return;
            }

            setConversation(value);
            const saved = sessionStorage.getItem(`${storageKey}:pending:${selected}`);

            if (saved && value.turns.some((turn) => turn.key === JSON.parse(saved).key)) {
                sessionStorage.removeItem(`${storageKey}:pending:${selected}`);
            }
        }

        setError('');
    }, [root, selected, storageKey]);
    useEffect(() => {
        mounted.current = true;
        let stopped = false;

        const poll = async () => {
            try {
                await refresh();
            } catch {
                if (!stopped) {
                    setError('Connection interrupted. Refresh to read retained work before sending again.');
                }
            }
        };

        void poll();
        const timer = setInterval(() => void poll(), 1500);

        return () => {
            stopped = true;
            mounted.current = false;
            clearInterval(timer);
        };
    }, [refresh]);

    const action = async (work: () => Promise<unknown>) => {
        setBusy(true);

        try {
            await work();
            await refresh();
        } catch {
            setError(
                'Request was not confirmed. Refresh to read retained work; an uncertain send keeps its original key.',
            );
        } finally {
            setBusy(false);
        }
    };

    return (
        <section
            aria-label="URCA research conversation"
            className="flex flex-col gap-3 rounded border p-4"
        >
            <h3 className="font-semibold">Research assistant</h3>
            <p className="text-muted-foreground text-sm">Model: {status.model ?? 'unavailable'}.</p>
            {(conversation?.profile_id ?? status.profile_id) === 'urca-file-analysis-v1' ? (
                <div
                    aria-label="Selected file analysis"
                    className="text-muted-foreground text-sm"
                >
                    <p>Artifact: {conversation?.artifact ?? status.artifact}</p>
                    <p>Provider: {conversation?.provider ?? status.provider}</p>
                    <p>
                        Static file analysis. Results cover the selected function; unavailable facets remain unknown.
                        Follow-ups use retained results.
                    </p>
                </div>
            ) : (
                <p className="text-muted-foreground text-sm">
                    Research observations stay in this conversation. Native identity and module coverage may be
                    unverified.
                </p>
            )}
            {!status.ready && (
                <p role="status">
                    The approved research or model binding is unavailable or changed. Retained history remains readable.
                </p>
            )}
            <div className="flex flex-wrap gap-3">
                <label>
                    Conversation{' '}
                    <select
                        aria-label="Research conversation"
                        className="bg-background rounded border p-2"
                        disabled={busy}
                        onChange={(event) => {
                            setSelected(event.target.value);
                            setConversation(undefined);
                            sessionStorage.setItem(storageKey, event.target.value);
                        }}
                        value={selected}
                    >
                        <option value="">Select a conversation</option>
                        {conversations.map((item) => (
                            <option
                                key={item.id}
                                value={item.id}
                            >
                                {item.id.slice(0, 8)} · {item.model}
                            </option>
                        ))}
                    </select>
                </label>
                <Button
                    disabled={busy || !status.ready}
                    onClick={() =>
                        void action(async () => {
                            const value = unwrapApiResponse(await api.post<Conversation>(root, {}));
                            sessionStorage.setItem(storageKey, value.id);
                            setSelected(value.id);
                            setConversation(value);
                        })
                    }
                >
                    New research conversation
                </Button>
                <Button
                    disabled={busy}
                    onClick={() => void action(refresh)}
                    variant="outline"
                >
                    Refresh research history
                </Button>
            </div>
            {error && <p role="alert">{error}</p>}
            {conversation?.turns.map((turn) => (
                <article
                    aria-label="Research turn"
                    className="space-y-2 rounded border p-3"
                    key={turn.id}
                >
                    <p className="font-medium whitespace-pre-wrap">{turn.input}</p>
                    <p role="status">
                        Turn: {turn.state}
                        {turn.cancel_requested ? ' · cancellation requested' : ''}
                    </p>
                    {turn.steps.map((step) => (
                        <div
                            className="text-muted-foreground text-sm"
                            key={step.id}
                        >
                            <p>
                                {step.tool}: {step.state}
                            </p>
                            {step.delivery?.operation_ref && (
                                <p className="break-all">Operation: {step.delivery.operation_ref}</p>
                            )}
                            {step.delivery?.evidence_ref && (
                                <p className="break-all">Evidence: {step.delivery.evidence_ref}</p>
                            )}
                            {step.delivery?.outcomes && (
                                <p>
                                    Execution: {step.delivery.outcomes.execution} · Result:{' '}
                                    {step.delivery.outcomes.semantic} · Retention: {step.delivery.outcomes.retention}
                                </p>
                            )}
                            {step.delivery?.cleanup && <p>Analysis cleanup: {step.delivery.cleanup}</p>}
                            {step.error && <p>{step.error}</p>}
                        </div>
                    ))}
                    {turn.answer && (
                        <div
                            aria-label="Research assistant answer"
                            className="min-w-0 overflow-hidden break-words whitespace-pre-wrap [&_pre]:overflow-x-auto"
                        >
                            <ReactMarkdown
                                disallowedElements={['img', 'a']}
                                remarkPlugins={[remarkGfm]}
                                skipHtml
                                unwrapDisallowed
                            >
                                {turn.answer}
                            </ReactMarkdown>
                        </div>
                    )}
                    {turn.error && <p>{turn.error}</p>}
                </article>
            ))}
            {selected && (
                <>
                    <label>
                        Message
                        <textarea
                            aria-label="Research message"
                            className="bg-background mt-1 block w-full rounded border p-2"
                            disabled={busy || Boolean(running)}
                            maxLength={4096}
                            onChange={(event) => setMessage(event.target.value)}
                            value={message}
                        />
                    </label>
                    <div className="flex flex-wrap gap-3">
                        <Button
                            disabled={busy || Boolean(running) || !current || (!message.trim() && !pending)}
                            onClick={() =>
                                void action(async () => {
                                    const saved = sessionStorage.getItem(pendingKey);
                                    const intent = saved
                                        ? JSON.parse(saved)
                                        : {
                                              expected_revision: conversation?.revision,
                                              key: crypto.randomUUID(),
                                              message,
                                          };
                                    sessionStorage.setItem(pendingKey, JSON.stringify(intent));
                                    await api.post(`${root}/${selected}/turns`, intent);
                                    sessionStorage.removeItem(pendingKey);
                                    setMessage('');
                                })
                            }
                        >
                            {pending ? 'Recover pending send' : 'Send research message'}
                        </Button>
                        {running && (
                            <Button
                                disabled={busy || running.cancel_requested}
                                onClick={() =>
                                    void action(() => api.post(`${root}/${selected}/turns/${running.id}/cancel`, {}))
                                }
                                variant="outline"
                            >
                                Cancel research turn
                            </Button>
                        )}
                        {conversation?.turns.some((turn) =>
                            turn.steps.some((step) => step.state === 'uncertain' || step.state === 'dispatching'),
                        ) && (
                            <Button
                                disabled={busy || Boolean(running) || !current}
                                onClick={() =>
                                    void action(() => api.post(`${root}/${selected}/recover`, {}, { timeout: 40000 }))
                                }
                                variant="outline"
                            >
                                Recover known operations
                            </Button>
                        )}
                    </div>
                    <p className="text-muted-foreground text-sm">
                        Cancelling ends this assistant turn. It does not stop the native process. Recovery reads
                        retained operation state without repeating an observation.
                    </p>
                </>
            )}
        </section>
    );
}
