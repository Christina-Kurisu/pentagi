import type { ReactNode } from 'react';

import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';

import { api, unwrapApiResponse } from '@/lib/axios';

export interface MCPInvocation {
    call_id: string;
    complete: boolean;
    generation: string;
    model_name: string;
    native_log: string;
    outcome: string;
    result_retained: boolean;
    semantic: string;
    toolcall_id: string;
}

export interface MCPModelState {
    advertised_models: string[];
    binding_revision?: string;
    endpoint?: string;
    mode: string;
    preserve_reasoning: boolean;
    provider?: string;
    requested_model?: string;
    result_reasoning: boolean;
    status: string;
    tool_protocol?: string;
}

export interface MCPState {
    bound: boolean;
    cleanup_required: boolean;
    disclosure?: string;
    enabled: boolean;
    generation: string;
    halt_requested: boolean;
    history_truncated: boolean;
    instance_id?: string;
    local_close_done: boolean;
    log_states: MCPInvocation[];
    model?: MCPModelState;
    native_cancellation: string;
    native_readiness: string;
    policy_revision: string;
    readiness: string;
    running: boolean;
    storage_available: boolean;
    total_invocations: number;
    unknown_work: boolean;
    workspace_id?: string;
}

export interface MCPWebInput {
    arguments_json?: string;
    catalog_revision?: string;
    contract_sha256?: string;
    message?: string;
    mode: 'chat' | 'tool';
    model_binding?: string;
    tool?: string;
}

export interface MCPWebResponse {
    call_id?: string;
    duplicate: boolean;
    generation: string;
    message?: string;
    outcome?: string;
    result_retained: boolean;
    semantic?: string;
}

export interface MCPWebTool {
    catalog_revision: string;
    contract_sha256: string;
    description: string;
    input_schema: unknown;
    name: string;
}

type MCPAction = 'halt' | 'investigate' | 'prepare' | 'reconcile' | 'run';
interface MCPContextValue {
    act: (action: MCPAction) => Promise<void>;
    error: null | string;
    loadResult: (invocation: MCPInvocation) => Promise<void>;
    pending: ReadonlySet<string>;
    refresh: () => Promise<void>;
    resetDelivery: () => void;
    result: null | string;
    state: MCPState | null;
    submit: (input: MCPWebInput) => Promise<void>;
    tools: MCPWebTool[];
    uncertainDelivery: boolean;
    webReply: MCPWebResponse | null;
}

const deliveryKey = (flowId: null | string, action: MCPAction) => `pentagi:mcp-delivery-v1:${flowId}:${action}`;
const webDeliveryKey = (flowId: null | string) => `pentagi:mcp-web-delivery-v1:${flowId}`;
const deliveryWarning = 'Delivery was not confirmed. Inspect status; another attempt uses the same request ID.';

function hasDelivery(flowId: null | string) {
    try {
        return Boolean(
            sessionStorage.getItem(deliveryKey(flowId, 'run')) ||
            sessionStorage.getItem(deliveryKey(flowId, 'investigate')) ||
            sessionStorage.getItem(webDeliveryKey(flowId)),
        );
    } catch {
        return false;
    }
}

const MCPContext = createContext<MCPContextValue | null>(null);

export function MCPProvider({ children, flowId }: { children: ReactNode; flowId: null | string }) {
    return (
        <MCPSession
            flowId={flowId}
            key={flowId}
        >
            {children}
        </MCPSession>
    );
}

export function useMCP() {
    const value = useContext(MCPContext);

    if (!value) {
        throw new Error('useMCP requires MCPProvider');
    }

    return value;
}

function MCPSession({ children, flowId }: { children: ReactNode; flowId: null | string }) {
    const [state, setState] = useState<MCPState | null>(null);
    const [statusError, setStatusError] = useState<null | string>(null);
    const [actionError, setActionError] = useState<null | string>(() => (hasDelivery(flowId) ? deliveryWarning : null));
    const [resultError, setResultError] = useState<null | string>(null);
    const [uncertainDelivery, setUncertainDelivery] = useState(() => hasDelivery(flowId));
    const [result, setResult] = useState<null | string>(null);
    const [pending, setPending] = useState<ReadonlySet<string>>(new Set());
    const [tools, setTools] = useState<MCPWebTool[]>([]);
    const [webReply, setWebReply] = useState<MCPWebResponse | null>(null);
    const webTicket = useRef<null | {
        input: string;
        payload: MCPWebInput & { generation: string; instance_id: string; policy_revision: string; request_id: string };
    }>(null);
    const epoch = useRef({ value: 0 });
    const sequence = useRef(0);
    const resultSequence = useRef(0);
    const accessEpoch = useRef(0);
    const identity = useRef<null | string>(null);
    const activeActions = useRef(new Set<MCPAction>());
    const applied = useRef(0);
    const base = flowId ? `/flows/${encodeURIComponent(flowId)}/mcp` : null;

    const refresh = useCallback(async () => {
        if (!base) {
            return;
        }

        const currentEpoch = epoch.current.value;
        const request = ++sequence.current;

        try {
            const value = unwrapApiResponse(await api.get<MCPState>(base));

            if (currentEpoch === epoch.current.value && request >= applied.current) {
                applied.current = request;
                const nextIdentity = JSON.stringify([
                    value.enabled,
                    value.bound,
                    value.workspace_id,
                    value.instance_id,
                    value.generation,
                    value.model?.binding_revision,
                    value.model?.status,
                ]);

                if (identity.current !== null && identity.current !== nextIdentity) {
                    resultSequence.current++;
                    accessEpoch.current++;
                    setResult(null);
                    setWebReply(null);
                    setTools([]);
                }

                identity.current = nextIdentity;
                setState(value);
                setStatusError(null);

                if (value.bound && value.readiness.endsWith('_ready')) {
                    const list = unwrapApiResponse(await api.get<MCPWebTool[]>(`${base}/tools`));

                    if (currentEpoch === epoch.current.value && request === applied.current) {
                        setTools(Array.isArray(list) ? list : []);
                    }
                } else {
                    setTools([]);
                }
            }
        } catch {
            if (currentEpoch === epoch.current.value && request >= applied.current) {
                applied.current = request;
                resultSequence.current++;
                accessEpoch.current++;
                identity.current = null;
                setState(null);
                setTools([]);
                setWebReply(null);
                setResult(null);
                setStatusError('MCP status is unavailable or access was denied.');
            }
        }
    }, [base]);

    useEffect(() => {
        const owner = epoch.current;
        owner.value++;
        const initial = setTimeout(() => void refresh(), 0);
        const timer = setInterval(() => void refresh(), 2000);

        return () => {
            owner.value++;
            clearTimeout(initial);
            clearInterval(timer);
        };
    }, [refresh]);

    const act = useCallback(
        async (action: MCPAction) => {
            if (
                !base ||
                !state ||
                activeActions.current.has(action) ||
                (action !== 'halt' && activeActions.current.size > 0)
            ) {
                return;
            }

            const currentEpoch = epoch.current.value;
            activeActions.current.add(action);
            setPending((value) => new Set([...value, action]));
            const createsObservation = action === 'run' || action === 'investigate';

            let requestId: string | undefined;
            let dispatched = false;
            let acknowledged = false;
            const storageKey = deliveryKey(flowId, action);

            try {
                if (createsObservation) {
                    const stored = sessionStorage.getItem(storageKey);

                    if (
                        stored &&
                        !/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i.test(stored)
                    ) {
                        throw new Error('Invalid delivery identity');
                    }

                    requestId = stored ?? crypto.randomUUID();
                    sessionStorage.setItem(storageKey, requestId);
                }

                dispatched = true;
                unwrapApiResponse(
                    await api.post<MCPState>(`${base}/${action}`, {
                        generation: state.generation,
                        policy_revision: state.policy_revision,
                        ...(createsObservation ? { request_id: requestId } : {}),
                    }),
                );

                acknowledged = true;

                if (createsObservation && sessionStorage.getItem(storageKey) === requestId) {
                    sessionStorage.removeItem(storageKey);
                }

                if (currentEpoch === epoch.current.value) {
                    setUncertainDelivery(hasDelivery(flowId));
                    setActionError(null);
                    await refresh();
                }
            } catch {
                if (currentEpoch === epoch.current.value) {
                    setUncertainDelivery(hasDelivery(flowId));
                    setActionError(
                        createsObservation
                            ? acknowledged
                                ? 'Delivery was acknowledged, but its identity could not be cleared. Inspect status before new work.'
                                : dispatched
                                  ? deliveryWarning
                                  : 'MCP request could not be prepared; no request was sent.'
                            : 'MCP action was refused or not confirmed. Refresh status before trying again.',
                    );
                }
            } finally {
                if (currentEpoch === epoch.current.value) {
                    activeActions.current.delete(action);
                    setPending((value) => new Set([...value].filter((item) => item !== action)));
                }
            }
        },
        [base, flowId, refresh, state],
    );

    const loadResult = useCallback(
        async (invocation: MCPInvocation) => {
            if (!base) {
                return;
            }

            const currentEpoch = epoch.current.value;
            const request = ++resultSequence.current;
            const access = accessEpoch.current;
            setResult(null);
            setResultError(null);

            try {
                const value = await api.getText(`${base}/results/${encodeURIComponent(invocation.call_id)}`, {
                    params: { generation: invocation.generation },
                });

                if (
                    currentEpoch === epoch.current.value &&
                    request === resultSequence.current &&
                    access === accessEpoch.current
                ) {
                    setResult(value);
                }
            } catch {
                if (
                    currentEpoch === epoch.current.value &&
                    request === resultSequence.current &&
                    access === accessEpoch.current
                ) {
                    setResultError('The retained result is unavailable or access was denied.');
                }
            }
        },
        [base],
    );

    const submit = useCallback(
        async (input: MCPWebInput) => {
            if (!base || !state || activeActions.current.size > 0 || !state.readiness.endsWith('_ready')) {
                return;
            }

            const currentEpoch = epoch.current.value;
            const access = accessEpoch.current;
            const selectedInput: MCPWebInput =
                input.mode === 'chat' ? { ...input, model_binding: state.model?.binding_revision ?? '' } : input;

            if (input.mode === 'chat' && state.model?.status !== 'ready') {
                setActionError(
                    'The local model binding is unavailable or has changed. Refresh its status before sending.',
                );

                return;
            }

            const serialized = JSON.stringify(selectedInput);

            try {
                const stored = sessionStorage.getItem(webDeliveryKey(flowId));

                if (stored && !webTicket.current) {
                    webTicket.current = JSON.parse(stored);
                }
            } catch {
                setActionError('Request identity could not be read. No request was sent.');

                return;
            }

            if (
                webTicket.current &&
                (webTicket.current.input !== serialized ||
                    webTicket.current.payload.instance_id !== state.instance_id ||
                    webTicket.current.payload.generation !== state.generation ||
                    webTicket.current.payload.policy_revision !== state.policy_revision)
            ) {
                setActionError(
                    'An earlier request has uncertain delivery. Retry it unchanged or inspect history before starting a new observation.',
                );

                return;
            }

            webTicket.current ??= {
                input: serialized,
                payload: {
                    ...selectedInput,
                    generation: state.generation,
                    instance_id: state.instance_id ?? '',
                    policy_revision: state.policy_revision,
                    request_id: crypto.randomUUID(),
                },
            };

            try {
                sessionStorage.setItem(webDeliveryKey(flowId), JSON.stringify(webTicket.current));
            } catch {
                setActionError('Request identity could not be retained. No request was sent.');

                return;
            }

            activeActions.current.add('run');
            setPending((value) => new Set([...value, 'request']));
            setWebReply(null);
            setResult(null);
            setActionError(null);

            try {
                const reply = unwrapApiResponse(
                    await api.post<MCPWebResponse>(`${base}/requests`, webTicket.current.payload, { timeout: 95000 }),
                );
                sessionStorage.removeItem(webDeliveryKey(flowId));
                webTicket.current = null;
                setUncertainDelivery(hasDelivery(flowId));

                if (currentEpoch !== epoch.current.value || access !== accessEpoch.current) {
                    return;
                }

                setWebReply(reply);

                if (reply.result_retained && reply.call_id) {
                    await loadResult({ call_id: reply.call_id, generation: reply.generation } as MCPInvocation);
                }

                await refresh();
            } catch {
                if (currentEpoch === epoch.current.value && access === accessEpoch.current) {
                    setUncertainDelivery(true);
                    setActionError(
                        'MCP request was refused or delivery was not confirmed. No automatic retry was made. Inspect history; retrying the unchanged request reuses its ID.',
                    );
                }
            } finally {
                if (currentEpoch === epoch.current.value) {
                    activeActions.current.delete('run');
                    setPending((value) => new Set([...value].filter((item) => item !== 'request')));
                }
            }
        },
        [base, flowId, state, loadResult, refresh],
    );

    const resetDelivery = useCallback(() => {
        if (activeActions.current.size > 0) {
            return;
        }

        try {
            sessionStorage.removeItem(deliveryKey(flowId, 'run'));
            sessionStorage.removeItem(deliveryKey(flowId, 'investigate'));
            sessionStorage.removeItem(webDeliveryKey(flowId));
            webTicket.current = null;
            setUncertainDelivery(false);
            setActionError(null);
        } catch {
            setActionError('Request identity could not be cleared. No new observation was started.');
        }
    }, [flowId]);

    return (
        <MCPContext.Provider
            value={{
                act,
                error: statusError ?? actionError ?? resultError,
                loadResult,
                pending,
                refresh,
                resetDelivery,
                result,
                state,
                submit,
                tools,
                uncertainDelivery,
                webReply,
            }}
        >
            {children}
        </MCPContext.Provider>
    );
}
