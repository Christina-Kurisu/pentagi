import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { useMCP } from '@/providers/mcp-provider';

export default function FlowMCPRequests({ chatOnly = false }: { chatOnly?: boolean }) {
    const {
        act,
        error,
        pending,
        resetDelivery,
        result,
        state,
        submit,
        tools = [],
        uncertainDelivery,
        webReply,
    } = useMCP();
    const [mode, setMode] = useState('chat');
    const [message, setMessage] = useState('');
    const [toolName, setToolName] = useState('');
    const [argumentsJSON, setArgumentsJSON] = useState('{}');
    const [submitted, setSubmitted] = useState('');
    const [validation, setValidation] = useState('');
    const tool = tools.find((item) => item.name === toolName) ?? tools[0];
    const ready = Boolean(
        state?.bound &&
        state.storage_available &&
        state.readiness.endsWith('_ready') &&
        !state.running &&
        !state.halt_requested &&
        !state.unknown_work,
    );
    const busy = pending.size > 0;
    const modelReady = state?.model?.status === 'ready';
    const direct = !chatOnly && mode === 'tool';

    return (
        <section
            aria-label="MCP requests"
            className="flex flex-col gap-3 rounded border p-4"
        >
            <h3 className="font-semibold">Send a request to MCP</h3>
            <p className="text-muted-foreground text-sm">
                This preview uses the qualified local model to choose one approved tool. Tool responses appear below; AI
                analysis of returned results is not yet available.
            </p>
            {state?.model && (
                <div
                    aria-label="Local model connection"
                    className="rounded border p-3 text-sm"
                >
                    <p>
                        Local model configuration: <strong>{state.model.status}</strong>
                    </p>
                    {state.model.requested_model && (
                        <p>
                            Requested model: {state.model.requested_model} · Provider: {state.model.provider}
                        </p>
                    )}
                    {state.model.advertised_models.length > 0 && (
                        <p>Advertised models: {state.model.advertised_models.join(', ')}</p>
                    )}
                    {state.model.endpoint && <p>Endpoint: {state.model.endpoint}</p>}
                    {state.model.tool_protocol && (
                        <p>
                            Tool protocol: {state.model.tool_protocol} · Reasoning preservation:{' '}
                            {state.model.preserve_reasoning ? 'enabled' : 'disabled'}
                        </p>
                    )}
                </div>
            )}
            {state?.enabled && !modelReady && (
                <p>
                    Configure a qualified local model binding on the server to enable chat. Direct approved tool calls
                    remain available.
                </p>
            )}
            {!state?.enabled && <p>MCP must be enabled in the backend deployment.</p>}
            {state?.enabled && !state.bound && (
                <p>
                    This flow has no approved MCP workspace binding. Configure it on the server before sending requests.
                </p>
            )}
            {state?.bound && !ready && (
                <Button
                    disabled={busy || state.halt_requested || state.running}
                    onClick={() => void act('prepare')}
                    variant="outline"
                >
                    Connect MCP workspace
                </Button>
            )}
            {!chatOnly && (
                <label className="text-sm">
                    Request mode
                    <select
                        aria-label="MCP request mode"
                        className="bg-background ml-2 rounded border p-2"
                        disabled={busy}
                        onChange={(event) => setMode(event.target.value)}
                        value={mode}
                    >
                        <option value="chat">Chat request</option>
                        <option value="tool">Direct tool</option>
                    </select>
                </label>
            )}
            {chatOnly && uncertainDelivery && (
                <Button
                    disabled={busy || !ready}
                    onClick={resetDelivery}
                    variant="outline"
                >
                    Start new observation after reviewing MCP history
                </Button>
            )}
            <form
                className="flex flex-col gap-3"
                onSubmit={(event) => {
                    event.preventDefault();
                    setValidation('');

                    if (direct) {
                        try {
                            const value: unknown = JSON.parse(argumentsJSON);

                            if (value === null || Array.isArray(value) || typeof value !== 'object') {
                                throw new Error();
                            }
                        } catch {
                            setValidation('Arguments must be a JSON object.');

                            return;
                        }

                        if (!tool) {
                            return;
                        }

                        setSubmitted(`${tool.name} ${argumentsJSON}`);
                        void submit({
                            arguments_json: argumentsJSON,
                            catalog_revision: tool.catalog_revision,
                            contract_sha256: tool.contract_sha256,
                            mode: 'tool',
                            tool: tool.name,
                        });
                    } else {
                        setSubmitted(message);
                        void submit({ message, mode: 'chat' });
                    }
                }}
            >
                {direct ? (
                    <>
                        <label className="flex flex-col gap-1 text-sm">
                            Approved tool
                            <select
                                aria-label="Approved MCP tool"
                                className="bg-background rounded border p-2"
                                disabled={busy}
                                onChange={(event) => setToolName(event.target.value)}
                                value={tool?.name ?? ''}
                            >
                                {!tool && <option value="">No approved tools available</option>}
                                {tools.map((item) => (
                                    <option
                                        key={item.name}
                                        value={item.name}
                                    >
                                        {item.name}
                                    </option>
                                ))}
                            </select>
                        </label>
                        {tool && (
                            <>
                                <p className="text-sm">{tool.description}</p>
                                <details>
                                    <summary className="cursor-pointer text-sm">Input schema</summary>
                                    <pre className="max-h-48 overflow-auto text-xs">
                                        {JSON.stringify(tool.input_schema, null, 2)}
                                    </pre>
                                </details>
                            </>
                        )}
                        <label className="flex flex-col gap-1 text-sm">
                            JSON arguments
                            <textarea
                                aria-label="MCP JSON arguments"
                                className="bg-background min-h-28 rounded border p-2 font-mono"
                                disabled={busy}
                                maxLength={16384}
                                onChange={(event) => setArgumentsJSON(event.target.value)}
                                value={argumentsJSON}
                            />
                        </label>
                    </>
                ) : (
                    <label className="flex flex-col gap-1 text-sm">
                        Your request
                        <textarea
                            aria-label="MCP chat request"
                            className="bg-background min-h-24 rounded border p-2"
                            disabled={busy}
                            maxLength={4096}
                            onChange={(event) => setMessage(event.target.value)}
                            placeholder="List modules in the paused debugger"
                            value={message}
                        />
                    </label>
                )}
                <Button
                    className="self-start"
                    disabled={!ready || busy || tools.length === 0 || (!direct && (!modelReady || !message.trim()))}
                    type="submit"
                >
                    {busy ? 'Waiting for MCP…' : direct ? 'Call MCP tool' : 'Send MCP request'}
                </Button>
            </form>
            {(validation || error) && <p role="alert">{validation || error}</p>}
            {submitted && (
                <p className="text-sm break-all">
                    <strong>Request:</strong> {submitted}
                </p>
            )}
            {webReply && (
                <div role="status">
                    {webReply.call_id
                        ? `Delivery: ${webReply.outcome} · Meaning: ${webReply.semantic}${webReply.duplicate ? ' · Existing invocation' : ''}`
                        : 'No tool dispatched.'}
                    {webReply.message && <p className="whitespace-pre-wrap">{webReply.message}</p>}
                </div>
            )}
            {result !== null && (
                <div>
                    <h4 className="font-medium">MCP server response (untrusted)</h4>
                    <pre
                        aria-label="MCP server response"
                        className="max-h-96 overflow-auto rounded border p-3 break-all whitespace-pre-wrap"
                    >
                        {result}
                    </pre>
                </div>
            )}
        </section>
    );
}
