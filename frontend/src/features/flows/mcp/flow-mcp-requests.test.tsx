import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { MCPProvider } from '@/providers/mcp-provider';

import FlowMCPRequests from './flow-mcp-requests';

const mocks = vi.hoisted(() => ({ get: vi.fn(), getText: vi.fn(), post: vi.fn() }));
vi.mock('@/lib/axios', async (original) => ({ ...(await original<typeof import('@/lib/axios')>()), api: mocks }));
const state = {
    bound: true,
    disclosure: 'rea_lab',
    enabled: true,
    generation: '1',
    halt_requested: false,
    instance_id: 'instance',
    log_states: [],
    model: {
        advertised_models: ['qwen-reasoning'],
        binding_revision: 'model-revision',
        endpoint: 'http://127.0.0.1:8080/v1',
        mode: 'tool_selection_preview',
        preserve_reasoning: true,
        provider: 'custom',
        requested_model: 'local-model',
        result_reasoning: false,
        status: 'ready',
        tool_protocol: 'qualified',
    },
    policy_revision: '2',
    readiness: 'rea_lab_ready',
    running: false,
    storage_available: true,
    unknown_work: false,
    workspace_id: 'owned',
};
const tool = {
    catalog_revision: 'revision',
    contract_sha256: 'abc',
    description: 'Observe status',
    input_schema: { type: 'object' },
    name: 'observe_debugger_status',
};
const success = (data: unknown) => ({ data, status: 'success' });
const panel = (flowId = '41') => (
    <MCPProvider flowId={flowId}>
        <FlowMCPRequests />
    </MCPProvider>
);

beforeEach(() => {
    vi.resetAllMocks();
    sessionStorage.clear();
    mocks.get.mockImplementation((url: string) => Promise.resolve(success(url.endsWith('/tools') ? [tool] : state)));
    mocks.post.mockResolvedValue(
        success({
            call_id: 'call-response',
            generation: '1',
            outcome: 'reply_received',
            result_retained: true,
            semantic: 'success',
        }),
    );
    mocks.getText.mockResolvedValue('{"address":18446744073709551615,"text":"<img src=x>"}');
});
afterEach(cleanup);

describe('FlowMCPRequests', () => {
    it('sends a chat request and shows the literal escaped server response inline', async () => {
        const view = render(panel());
        fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'List debugger modules' } });
        const send = screen.getByRole('button', { name: 'Send MCP request' });
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.click(send);
        await screen.findByLabelText('MCP server response');
        expect(mocks.post).toHaveBeenCalledWith(
            '/flows/41/mcp/requests',
            expect.objectContaining({
                generation: '1',
                instance_id: 'instance',
                message: 'List debugger modules',
                mode: 'chat',
                model_binding: 'model-revision',
                policy_revision: '2',
                request_id: expect.any(String),
            }),
            { timeout: 95000 },
        );
        expect(screen.getByLabelText('MCP server response').textContent).toContain('18446744073709551615');
        expect(view.container.querySelector('img')).toBeNull();
    });
    it('sends original JSON argument bytes and the selected approved contract', async () => {
        render(panel());
        fireEvent.change(screen.getByLabelText('MCP request mode'), { target: { value: 'tool' } });
        const args = '{ "address":18446744073709551615 }';
        fireEvent.change(screen.getByLabelText('MCP JSON arguments'), { target: { value: args } });
        const send = screen.getByRole('button', { name: 'Call MCP tool' });
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.click(send);
        await waitFor(() =>
            expect(mocks.post).toHaveBeenCalledWith(
                '/flows/41/mcp/requests',
                expect.objectContaining({
                    arguments_json: args,
                    catalog_revision: 'revision',
                    contract_sha256: 'abc',
                    mode: 'tool',
                    tool: 'observe_debugger_status',
                }),
                { timeout: 95000 },
            ),
        );
    });
    it('never automatically retries an ambiguous request and reuses its ID only for unchanged input', async () => {
        mocks.post.mockRejectedValue(new Error('lost reply'));
        const view = render(panel());
        fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
        let send = screen.getByRole('button', { name: 'Send MCP request' });
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.click(send);
        await screen.findByText(/No automatic retry was made/);
        expect(mocks.post).toHaveBeenCalledTimes(1);
        view.unmount();
        render(panel());
        fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
        send = screen.getByRole('button', { name: 'Send MCP request' });
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.click(send);
        await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(2));
        expect(mocks.post.mock.calls[0]?.[1]).toEqual(mocks.post.mock.calls[1]?.[1]);
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Different request' } });
        fireEvent.click(send);
        await screen.findByText(/Retry it unchanged/);
        expect(mocks.post).toHaveBeenCalledTimes(2);
    });
    it('removes results when navigating to another flow', async () => {
        const view = render(panel());
        fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
        const send = screen.getByRole('button', { name: 'Send MCP request' });
        await waitFor(() => expect(send).toBeEnabled());
        fireEvent.click(send);
        await screen.findByLabelText('MCP server response');
        view.rerender(panel('42'));
        expect(screen.queryByLabelText('MCP server response')).not.toBeInTheDocument();
    });
});

it('shows the real qualified model and disables chat for an unavailable binding while direct tools remain usable', async () => {
    mocks.get.mockImplementation((url: string) =>
        Promise.resolve(
            success(
                url.endsWith('/tools')
                    ? [tool]
                    : { ...state, model: { ...state.model, binding_revision: '', status: 'changed' } },
            ),
        ),
    );
    render(panel());
    await screen.findByText(/Requested model: local-model/);
    expect(screen.getByText(/Advertised models: qwen-reasoning/)).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
    expect(screen.getByRole('button', { name: 'Send MCP request' })).toBeDisabled();
    fireEvent.change(screen.getByLabelText('MCP request mode'), { target: { value: 'tool' } });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Call MCP tool' })).toBeEnabled());
    expect(mocks.post).not.toHaveBeenCalled();
});

it('rejects a pending intent after the model binding changes', async () => {
    mocks.post.mockRejectedValue(new Error('lost reply'));
    const view = render(panel());
    fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
    const send = screen.getByRole('button', { name: 'Send MCP request' });
    await waitFor(() => expect(send).toBeEnabled());
    fireEvent.click(send);
    await screen.findByText(/No automatic retry was made/);
    view.unmount();
    mocks.get.mockImplementation((url: string) =>
        Promise.resolve(
            success(
                url.endsWith('/tools')
                    ? [tool]
                    : { ...state, model: { ...state.model, binding_revision: 'changed-binding' } },
            ),
        ),
    );
    render(panel());
    fireEvent.change(screen.getByLabelText('MCP chat request'), { target: { value: 'Read status' } });
    const retry = screen.getByRole('button', { name: 'Send MCP request' });
    await waitFor(() => expect(retry).toBeEnabled());
    fireEvent.click(retry);
    await screen.findByText(/Retry it unchanged/);
    expect(mocks.post).toHaveBeenCalledTimes(1);
});
