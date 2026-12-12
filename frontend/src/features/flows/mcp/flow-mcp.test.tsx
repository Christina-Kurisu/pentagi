import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { MCPState } from '@/providers/mcp-provider';

import FlowMCP from '@/features/flows/mcp/flow-mcp';
import { MCPProvider } from '@/providers/mcp-provider';

const mocks = vi.hoisted(() => ({ get: vi.fn(), getText: vi.fn(), post: vi.fn() }));
vi.mock('@/lib/axios', async (original) => ({ ...(await original<typeof import('@/lib/axios')>()), api: mocks }));

function state(overrides: Partial<MCPState> = {}): MCPState {
    return {
        bound: true,
        cleanup_required: true,
        disclosure: 'local_mock',
        enabled: true,
        generation: '18446744073709551615',
        halt_requested: false,
        history_truncated: false,
        instance_id: 'Fixture instance',
        local_close_done: false,
        log_states: [
            {
                call_id: 'call-owned',
                complete: true,
                generation: '1',
                model_name: 'fixture',
                native_log: 'consistent',
                outcome: 'reply_received',
                result_retained: true,
                semantic: 'tool_error',
                toolcall_id: '1',
            },
        ],
        native_cancellation: 'unconfirmed',
        native_readiness: 'unverified',
        policy_revision: '2',
        readiness: 'mock_ready',
        running: false,
        storage_available: true,
        total_invocations: 1,
        unknown_work: false,
        workspace_id: 'Owned workspace',
        ...overrides,
    };
}

const success = (value: MCPState) => ({ data: value, status: 'success' });
const panel = (flowId = '41') => (
    <MCPProvider flowId={flowId}>
        <FlowMCP />
    </MCPProvider>
);

beforeEach(() => {
    vi.resetAllMocks();
    sessionStorage.clear();
    mocks.get.mockResolvedValue(success(state()));
});
afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
});

describe('FlowMCP', () => {
    it('keeps the REA lab readiness distinct and exposes only explicit lab controls', async () => {
        mocks.get.mockResolvedValue(success(state({ disclosure: 'rea_mock', readiness: 'approval_required' })));
        const view = render(panel());
        expect(await screen.findByRole('button', { name: 'Prepare REA lab' })).toBeEnabled();
        expect(screen.getByRole('button', { name: 'Investigate mock modules' })).toBeDisabled();
        expect(screen.getByText(/Native identity and inventory completeness remain unverified/)).toBeInTheDocument();
        view.unmount();
        mocks.get.mockResolvedValue(success(state({ disclosure: 'rea_mock', readiness: 'rea_mock_ready' })));
        render(panel());
        expect(await screen.findByRole('button', { name: 'Observe debugger status' })).toBeEnabled();
        expect(screen.getByRole('button', { name: 'Investigate mock modules' })).toBeEnabled();
        expect(screen.queryByRole('button', { name: 'Run mock investigation' })).not.toBeInTheDocument();
    });

    it.each(['approval_required', 'rea_mock_ready', 'rea_lab_ready'])(
        'routes the real lab controls only under matching %s readiness',
        async (readiness) => {
            mocks.get.mockResolvedValue(success(state({ disclosure: 'rea_lab', readiness })));
            render(panel());
            expect(await screen.findByRole('button', { name: 'Prepare real x64dbg lab' })).toBeEnabled();
            const investigate = screen.getByRole('button', { name: 'Investigate loaded modules' });

            if (readiness === 'rea_lab_ready') {
                expect(investigate).toBeEnabled();
            } else {
                expect(investigate).toBeDisabled();
            }

            expect(screen.getByText(/connection is unencrypted/)).toBeInTheDocument();
            expect(screen.queryByRole('button', { name: 'Investigate mock modules' })).not.toBeInTheDocument();
        },
    );

    it('shows truthful status and renders retained bytes without parsing numbers or HTML', async () => {
        const raw = '{"untrusted":true,"address":18446744073709551615,"text":"<img src=x onerror=alert(1)>"}';
        mocks.getText.mockResolvedValue(raw);
        const { container } = render(panel());
        await screen.findByText(/Native readiness: unverified/);
        expect(screen.getByText(/Meaning: tool_error/)).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: 'View retained result' }));
        await waitFor(() => expect(container.querySelector('pre')?.textContent).toBe(raw));
        expect(container.querySelector('img')).toBeNull();
        expect(mocks.getText).toHaveBeenCalledWith('/flows/41/mcp/results/call-owned', { params: { generation: '1' } });
    });

    it.each(['run', 'investigate'] as const)(
        'keeps halt available during %s and preserves exact generation and idempotency tokens',
        async (action) => {
            let finish: ((value: unknown) => void) | undefined;
            mocks.post.mockImplementation((url: string) =>
                url.endsWith(`/${action}`)
                    ? new Promise((resolve) => {
                          finish = resolve;
                      })
                    : Promise.resolve(success(state({ halt_requested: true, readiness: 'halted' }))),
            );
            vi.spyOn(crypto, 'randomUUID').mockReturnValue('304ca0d5-1d51-4d13-9cc9-10e2ef0baeed');
            render(panel());
            const button = action === 'run' ? 'Run mock step' : 'Run mock investigation';
            fireEvent.click(await screen.findByRole('button', { name: button }));
            expect(screen.getByRole('button', { name: button })).toBeDisabled();
            expect(screen.getByRole('button', { name: 'Halt MCP' })).toBeEnabled();
            fireEvent.click(screen.getByRole('button', { name: 'Halt MCP' }));
            await waitFor(() =>
                expect(mocks.post).toHaveBeenCalledWith('/flows/41/mcp/halt', {
                    generation: '18446744073709551615',
                    policy_revision: '2',
                }),
            );
            expect(mocks.post).toHaveBeenCalledWith(`/flows/41/mcp/${action}`, {
                generation: '18446744073709551615',
                policy_revision: '2',
                request_id: '304ca0d5-1d51-4d13-9cc9-10e2ef0baeed',
            });
            await act(async () => finish?.(success(state())));
        },
    );

    it('clears owned observations on navigation and ignores a late result from the previous flow', async () => {
        let finish: ((value: string) => void) | undefined;
        mocks.getText.mockResolvedValueOnce('PRIVATE_ALREADY_SHOWN').mockImplementation(
            () =>
                new Promise<string>((resolve) => {
                    finish = resolve;
                }),
        );
        const view = render(panel());
        fireEvent.click(await screen.findByRole('button', { name: 'View retained result' }));
        await screen.findByText('PRIVATE_ALREADY_SHOWN');
        mocks.get.mockResolvedValue(success(state({ workspace_id: 'New owner view' })));
        view.rerender(panel('42'));
        await screen.findByText(/New owner view/);
        expect(screen.queryByText('PRIVATE_ALREADY_SHOWN')).not.toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', { name: 'View retained result' }));
        mocks.get.mockResolvedValue(success(state({ workspace_id: 'Third owner view' })));
        view.rerender(panel('43'));
        await screen.findByText(/Third owner view/);
        await act(async () => finish?.('PRIVATE_OLD_FLOW_RESULT'));
        expect(screen.queryByText('PRIVATE_OLD_FLOW_RESULT')).not.toBeInTheDocument();
    });
});

it('retains delivery identity and uncertainty through refresh until an action is acknowledged', async () => {
    mocks.post.mockRejectedValueOnce({ statusCode: 503 }).mockResolvedValue(success(state()));
    vi.spyOn(crypto, 'randomUUID')
        .mockReturnValueOnce('304ca0d5-1d51-4d13-9cc9-10e2ef0baeed')
        .mockReturnValueOnce('a8b1ec7d-b804-4d7c-9d50-e6990add3687');
    let view = render(panel());
    let run = await screen.findByRole('button', { name: 'Run mock investigation' });
    fireEvent.click(run);
    await screen.findByText(/Delivery was not confirmed/);
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() => expect(mocks.get.mock.calls.filter(([url]) => url === '/flows/41/mcp')).toHaveLength(2));
    expect(screen.getByText(/Delivery was not confirmed/)).toBeInTheDocument();
    view.unmount();
    view = render(panel());
    run = await screen.findByRole('button', { name: 'Run mock investigation' });
    expect(screen.getByText(/Delivery was not confirmed/)).toBeInTheDocument();
    fireEvent.click(run);
    await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(2));
    expect(mocks.post.mock.calls[0]?.[1]).toEqual(mocks.post.mock.calls[1]?.[1]);
    await waitFor(() => expect(run).toBeEnabled());
    expect(screen.queryByText(/Delivery was not confirmed/)).not.toBeInTheDocument();
    fireEvent.click(run);
    await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(3));
    expect(mocks.post.mock.calls[2]?.[1].request_id).toBe('a8b1ec7d-b804-4d7c-9d50-e6990add3687');
});

it('keeps the newest selected result and discards pending reads after an access failure', async () => {
    const first = state().log_states[0]!;
    mocks.get.mockResolvedValue(success(state({ log_states: [first, { ...first, call_id: 'second-call' }] })));
    const finishes: Array<(value: string) => void> = [];
    mocks.getText.mockImplementation(() => new Promise<string>((resolve) => finishes.push(resolve)));
    render(panel());
    const buttons = await screen.findAllByRole('button', { name: 'View retained result' });
    fireEvent.click(buttons[0]!);
    fireEvent.click(buttons[1]!);
    await act(async () => finishes[1]?.('SECOND_OBSERVATION'));
    await act(async () => finishes[0]?.('FIRST_OBSERVATION'));
    expect(screen.getByText('SECOND_OBSERVATION')).toBeInTheDocument();
    expect(screen.queryByText('FIRST_OBSERVATION')).not.toBeInTheDocument();
    fireEvent.click(buttons[0]!);
    mocks.get.mockRejectedValueOnce(new Error('denied'));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await screen.findByText('MCP status is unavailable or access was denied.');
    await act(async () => finishes[2]?.('STALE_AFTER_DENIAL'));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await screen.findByText(/Owned workspace/);
    expect(screen.queryByText('STALE_AFTER_DENIAL')).not.toBeInTheDocument();
});

it('requires an explicit new observation to replace an uncertain identity', async () => {
    mocks.post.mockRejectedValueOnce({ statusCode: 503 }).mockResolvedValue(success(state()));
    vi.spyOn(crypto, 'randomUUID')
        .mockReturnValueOnce('304ca0d5-1d51-4d13-9cc9-10e2ef0baeed')
        .mockReturnValueOnce('a8b1ec7d-b804-4d7c-9d50-e6990add3687');
    render(panel());
    const run = await screen.findByRole('button', { name: 'Run mock investigation' });
    fireEvent.click(run);
    await screen.findByText(/Delivery was not confirmed/);
    fireEvent.click(screen.getByRole('button', { name: 'Start new observation' }));
    fireEvent.click(run);
    await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(2));
    expect(mocks.post.mock.calls[1]?.[1].request_id).toBe('a8b1ec7d-b804-4d7c-9d50-e6990add3687');
});

it('refuses dispatch when its delivery identity cannot be retained', async () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new Error('storage disabled');
    });
    render(panel());
    fireEvent.click(await screen.findByRole('button', { name: 'Run mock investigation' }));
    await screen.findByText('MCP request could not be prepared; no request was sent.');
    expect(mocks.post).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Run mock investigation' })).toBeEnabled();
});

it('shows unbound ownership without claiming a storage failure or enabling controls', async () => {
    mocks.get.mockResolvedValue(
        success(state({ bound: false, log_states: [], readiness: 'unbound', storage_available: false })),
    );
    render(panel());
    await screen.findByText('unbound');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Run mock investigation' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Halt MCP' })).toBeDisabled();
});
