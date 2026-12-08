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
    uncertainDelivery: boolean;
}

const deliveryKey = (flowId: null | string, action: MCPAction) => `pentagi:mcp-delivery-v1:${flowId}:${action}`;
const deliveryWarning = 'Delivery was not confirmed. Inspect status; another attempt uses the same request ID.';

function hasDelivery(flowId: null | string) {
    try {
        return Boolean(
            sessionStorage.getItem(deliveryKey(flowId, 'run')) ||
            sessionStorage.getItem(deliveryKey(flowId, 'investigate')),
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
                ]);

                if (identity.current !== null && identity.current !== nextIdentity) {
                    resultSequence.current++;
                    accessEpoch.current++;
                    setResult(null);
                }

                identity.current = nextIdentity;
                setState(value);
                setStatusError(null);
            }
        } catch {
            if (currentEpoch === epoch.current.value && request >= applied.current) {
                applied.current = request;
                resultSequence.current++;
                accessEpoch.current++;
                identity.current = null;
                setState(null);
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

    const resetDelivery = useCallback(() => {
        if (activeActions.current.size > 0) {
            return;
        }

        try {
            sessionStorage.removeItem(deliveryKey(flowId, 'run'));
            sessionStorage.removeItem(deliveryKey(flowId, 'investigate'));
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
                uncertainDelivery,
            }}
        >
            {children}
        </MCPContext.Provider>
    );
}
