import { useCallback, useEffect, useRef, useState } from 'react';

import { Button } from '@/components/ui/button';
import { api, unwrapApiResponse } from '@/lib/axios';

interface Answer {
    answer: string;
    citation?: string;
    input_tokens?: number;
    partial?: boolean;
    proposal: boolean;
}
interface Citation {
    Conversation: string;
    Evidence: string;
    Operation: string;
    Scope: string;
}
interface RecordView {
    CaptureKind: string;
    Facts?: {
        artifact_sha256?: string;
        captured_at?: string;
        limitations?: string[];
        provider_ref?: string;
        pseudocode?: string;
        relationship_coverage?: unknown;
    };
    Format: string;
    Operation: {
        cleanup: string;
        error?: string;
        outcomes: Record<string, string>;
        phase: string;
        quarantined: boolean;
    };
    Ref: Citation;
    SourceSHA256: string;
    Validity: string;
}

interface View {
    admission: string;
    artifact: string;
    assistance?: string;
    budget?: {
        context_tokens: number;
        input_tokens: number;
        max_input_tokens: number;
        output_tokens: number;
        timeout_seconds: number;
    };
    can_run: boolean;
    history: boolean;
    procedure: string;
    project: { Context: Record<string, string>; Incompatible?: string[]; Next: number; Records?: Citation[] };
    provider: string;
    review?: string;
    runs: { evidence?: string; id: string; operation?: string; state: string }[];
    workload?: string;
}

export default function ManualResearch({ flowId }: { flowId: string }) {
    const root = `/flows/${flowId}/urca/manual`;
    const [view, setView] = useState<View>();
    const [record, setRecord] = useState<RecordView>();
    const [runId, setRunId] = useState('');
    const [assisted, setAssisted] = useState(false);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const locked = useRef(false);

    const action = async (fn: () => Promise<void>) => {
        if (locked.current) {
            return;
        }

        locked.current = true;
        setBusy(true);
        setError('');
        setRecord(undefined);
        setRunId('');

        try {
            await fn();
        } catch {
            setView(undefined);
            setError(
                'Request unavailable or unconfirmed. Refresh and look up the saved run before requesting new work.',
            );
        } finally {
            locked.current = false;
            setBusy(false);
        }
    };

    const refresh = useCallback(
        async (offset = 0) => {
            const value = unwrapApiResponse(await api.get<View>(`${root}?offset=${offset}`));
            setView(value);
        },
        [root],
    );
    useEffect(() => {
        let active = true;
        void api
            .get<View>(root)
            .then((response) => {
                if (active) {
                    setView(unwrapApiResponse(response));
                }
            })
            .catch(() => {
                if (active) {
                    setError('Project unavailable. Check access and host storage.');
                }
            });

        return () => {
            active = false;
        };
    }, [root]);

    const lookup = async (id: string) => {
        const value = unwrapApiResponse(await api.get<RecordView>(`${root}/runs/${id}`));
        await refresh();
        setRunId(id);
        setRecord(value);
    };

    const review = async () => setView(unwrapApiResponse(await api.post<View>(`${root}/review`, {})));

    const confirm = async () => {
        if (!view?.review) {
            return;
        }

        const { id } = unwrapApiResponse(await api.post<{ id: string }>(`${root}/run`, { review: view.review }));
        await lookup(id);
    };

    const citation = async (ref: Citation) => {
        setRecord(
            unwrapApiResponse(
                await api.post<RecordView>(`${root}/citation`, {
                    conversation: ref.Conversation,
                    evidence: ref.Evidence,
                    operation: ref.Operation,
                    scope: ref.Scope,
                }),
            ),
        );
    };

    const configured = view?.assistance === 'configured';
    const subject = view?.project.Context;

    return (
        <section
            aria-label="Manual research"
            className="flex min-h-0 flex-col gap-3 overflow-y-auto p-2 text-sm"
        >
            <div className="flex items-center justify-between">
                <h3 className="font-semibold">{assisted && configured ? 'Assisted research' : 'Manual research'}</h3>
                <Button
                    disabled={busy}
                    onClick={() => void action(() => refresh())}
                    variant="outline"
                >
                    Refresh
                </Button>
            </div>
            {error && <p role="alert">{error}</p>}
            {view && (
                <>
                    <div className="space-y-1 rounded border p-3 break-words">
                        <p className="font-medium">
                            {subject?.project_ref} · {view.artifact}
                        </p>
                        <p>
                            {subject?.artifact_ref} · {subject?.environment_ref}
                        </p>
                        <p>
                            {view.provider} · {subject?.provider_binding_ref} · revision {subject?.binding_revision}
                        </p>
                        <p>
                            History {view.history ? 'available' : 'unavailable'} · Admission {view.admission}
                        </p>
                        <p>Provider reachability unchecked</p>
                        {view.workload && (
                            <p role="status">
                                {view.workload === 'busy'
                                    ? 'Workstation busy. Saved records remain available.'
                                    : 'An inspection is pending. Look up the run to update its status.'}
                            </p>
                        )}
                        <div className="flex flex-wrap gap-2">
                            <Button
                                aria-pressed={!assisted || !configured}
                                disabled={busy}
                                onClick={() => setAssisted(false)}
                                variant="outline"
                            >
                                Manual
                            </Button>
                            <Button
                                aria-pressed={assisted && configured}
                                disabled={busy || !configured}
                                onClick={() => setAssisted(true)}
                                variant="outline"
                            >
                                Assisted
                            </Button>
                            <Button
                                disabled
                                variant="outline"
                            >
                                Delegated
                            </Button>
                        </div>
                        <p>
                            {configured
                                ? 'Assistance configured. Inference availability is checked on request.'
                                : view.assistance === 'edit_required'
                                  ? 'Assistance requires edit access.'
                                  : view.assistance === 'binding_unavailable'
                                    ? 'Model binding or disclosure permission unavailable.'
                                    : 'Assistance is off for this project.'}
                        </p>
                        {configured && assisted && !record && <p>View a saved observation to ask about it.</p>}
                    </div>
                    {view.review ? (
                        <div className="space-y-2 rounded border p-3">
                            <h4>Review one static inspection</h4>
                            <p>
                                {view.procedure} in {view.artifact} using {view.provider}
                            </p>
                            <p>
                                Reads the artifact, changes the provider session and may launch analysis or write a
                                workspace. The target stays unexecuted.
                            </p>
                            <p>
                                180 seconds for analysis · 15 seconds for cleanup · 8 KiB inline · 2 MiB evidence. This
                                profile has no native cancellation.
                            </p>
                            <Button
                                disabled={busy}
                                onClick={() => void action(confirm)}
                            >
                                Confirm one run
                            </Button>
                            <Button
                                disabled={busy}
                                onClick={() => void action(() => refresh())}
                                variant="outline"
                            >
                                Discard review
                            </Button>
                        </div>
                    ) : (
                        <Button
                            disabled={busy || !view.can_run}
                            onClick={() => void action(review)}
                        >
                            Review run
                        </Button>
                    )}
                    {view.runs.map((run) => (
                        <div
                            className="space-y-1 break-all"
                            key={run.id}
                        >
                            <p>
                                {run.state} · {run.operation ?? run.id}
                            </p>
                            <Button
                                disabled={busy || run.state === 'refused'}
                                onClick={() => void action(() => lookup(run.id))}
                                variant="outline"
                            >
                                {run.state === 'refused'
                                    ? 'Request refused'
                                    : run.evidence
                                      ? `View ${run.evidence.slice(0, 15)}…`
                                      : 'Look up run'}
                            </Button>
                        </div>
                    ))}
                    {record && <Outcome item={record} />}
                    {assisted &&
                        configured &&
                        record &&
                        (record.Ref.Evidence && record.Validity === 'historical' ? (
                            <Assistance
                                item={record}
                                key={record.Ref.Operation}
                                root={root}
                                run={runId}
                                view={view}
                            />
                        ) : (
                            <p>Assistance requires a completed observation with retained evidence.</p>
                        ))}
                    {!!view.project.Incompatible?.length && <p>Older records have a different binding or subject.</p>}
                    {view.project.Records?.map((ref) => (
                        <Button
                            disabled={busy}
                            key={ref.Operation}
                            onClick={() => void action(() => citation(ref))}
                            variant="outline"
                        >
                            View {ref.Operation}
                        </Button>
                    ))}
                    {view.project.Next > 0 && (
                        <Button
                            disabled={busy}
                            onClick={() => void action(() => refresh(view.project.Next))}
                        >
                            Next records
                        </Button>
                    )}
                </>
            )}
        </section>
    );
}

function Assistance({ item, root, run, view }: { item: RecordView; root: string; run: string; view: View }) {
    const [question, setQuestion] = useState('');
    const [extended, setExtended] = useState(false);
    const [answer, setAnswer] = useState<Answer>();
    const [pending, setPending] = useState(false);
    const [error, setError] = useState('');
    const active = useRef<AbortController | null>(null);
    useEffect(() => () => active.current?.abort(), []);

    const submit = async (mode: 'ask' | 'current' | 'explain') => {
        if (active.current) {
            return;
        }

        const request = new AbortController();
        active.current = request;
        setAnswer(undefined);
        setPending(true);
        setError('');

        try {
            const result = unwrapApiResponse(
                await api.post<Answer>(
                    root + '/assist',
                    {
                        ...(extended && mode !== 'current' ? { extended: true } : {}),
                        conversation: item.Ref.Conversation,
                        evidence: item.Ref.Evidence,
                        mode,
                        operation: item.Ref.Operation,
                        question: mode === 'ask' ? question : '',
                        run,
                        scope: item.Ref.Scope,
                    },
                    { signal: request.signal, timeout: ((view.budget?.timeout_seconds ?? 60) + 10) * 1000 },
                ),
            );

            if (!request.signal.aborted) {
                setAnswer(result);
            }
        } catch (failure) {
            const busy = (failure as null | { statusCode?: number })?.statusCode === 409;
            setError(
                request.signal.aborted
                    ? 'Explanation cancelled.'
                    : busy
                      ? 'Workstation busy or observation changed. Refresh and try again.'
                      : 'No verified answer. Check model availability or select a narrower observation.',
            );
        } finally {
            active.current = null;
            setPending(false);
        }
    };

    return (
        <section
            aria-label="Evidence assistance"
            className="space-y-2 rounded border p-3"
        >
            <p>
                Ask or Explain sends one historical excerpt to the configured model. It cannot verify current
                conditions.
            </p>
            {view.budget && (
                <div className="space-y-1">
                    <p>
                        Input limit {extended ? view.budget.max_input_tokens : view.budget.input_tokens} tokens · Output
                        limit {view.budget.output_tokens} · Timeout {view.budget.timeout_seconds}s
                    </p>
                    {view.budget.max_input_tokens > view.budget.input_tokens && (
                        <label className="flex items-center gap-2">
                            <input
                                checked={extended}
                                disabled={pending}
                                onChange={(e) => setExtended(e.target.checked)}
                                type="checkbox"
                            />
                            Use a larger excerpt for this record
                        </label>
                    )}
                </div>
            )}
            <textarea
                aria-label="Question about this record"
                className="w-full rounded border p-2"
                disabled={pending}
                maxLength={1024}
                onChange={(e) => setQuestion(e.target.value)}
                placeholder="What does this record show?"
                value={question}
            />
            <div className="flex flex-wrap gap-2">
                <Button
                    disabled={pending || !question.trim()}
                    onClick={() => void submit('ask')}
                >
                    Ask
                </Button>
                <Button
                    disabled={pending}
                    onClick={() => void submit('explain')}
                    variant="outline"
                >
                    Explain
                </Button>
                <Button
                    disabled={pending}
                    onClick={() => void submit('current')}
                    variant="outline"
                >
                    Is this current?
                </Button>
                {pending && (
                    <Button
                        onClick={() => active.current?.abort()}
                        variant="outline"
                    >
                        Cancel explanation
                    </Button>
                )}
            </div>
            {error && <p role="alert">{error}</p>}
            {answer && (
                <div
                    className="space-y-1 break-words"
                    role="status"
                >
                    <p>{answer.citation ? 'Model interpretation of historical evidence' : 'Evidence gap'}</p>
                    {answer.partial && (
                        <p>Only the beginning of this observation fit. The answer may omit later details.</p>
                    )}
                    {answer.input_tokens && <p>Rendered input · {answer.input_tokens} tokens</p>}
                    <p className="whitespace-pre-wrap">{answer.answer}</p>
                    {answer.citation && <p>Source · {answer.citation}</p>}
                    {answer.proposal && (
                        <p>
                            {view.can_run
                                ? 'Proposal only. Choose Review run to inspect ' +
                                  view.procedure +
                                  ' in ' +
                                  view.artifact +
                                  ' with ' +
                                  view.provider +
                                  '. A separate confirmation is required.'
                                : 'A fresh observation is currently unavailable.'}
                        </p>
                    )}
                </div>
            )}
        </section>
    );
}

function Outcome({ item }: { item: RecordView }) {
    const { Facts: facts, Operation: op } = item;

    return (
        <section
            aria-label="Operation details"
            className="space-y-2 rounded border p-3 break-all"
        >
            <h4 className="font-medium">
                {item.Validity} · {op.phase}
            </h4>
            <p>Operation {item.Ref.Operation}</p>
            <p>
                Execution {op.outcomes.execution} · Result {op.outcomes.semantic} · Coverage {op.outcomes.completeness}
            </p>
            <p>
                Retention {op.outcomes.retention} · Cleanup {op.cleanup}
            </p>
            {op.quarantined && <p>Resource quarantined. Review its state before further work.</p>}
            {op.error && (
                <p role="alert">
                    {['analysis_provider_unavailable', 'provider_unavailable'].includes(op.error)
                        ? 'Provider unavailable. Retained records remain accessible.'
                        : 'Reported issue · ' + op.error}
                </p>
            )}
            <p>Evidence {item.Ref.Evidence || 'unavailable'}</p>
            <p>
                Source {facts?.provider_ref ?? item.Format} · {item.CaptureKind} · {item.SourceSHA256 || 'unknown'}
            </p>
            <p>
                Captured {facts?.captured_at ?? 'at an unknown time'} · Artifact SHA-256{' '}
                {facts?.artifact_sha256 ?? 'unknown'}
            </p>
            {facts?.relationship_coverage != null && (
                <p>Relationship coverage {JSON.stringify(facts.relationship_coverage)}</p>
            )}
            {facts?.limitations?.map((line, i) => (
                <p key={i}>{line}</p>
            ))}
            {facts?.pseudocode && <pre className="overflow-x-auto whitespace-pre-wrap">{facts.pseudocode}</pre>}
        </section>
    );
}
