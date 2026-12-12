import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import FlowURCAAssistant, { ResearchConversation } from './flow-urca-assistant';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/lib/axios', () => ({ api: mocks, unwrapApiResponse: (value: unknown) => value }));
vi.mock('@/providers/flow-provider', () => ({ useFlow: () => ({ flowId: '41' }) }));
vi.mock('@/features/flows/messages/flow-assistant-messages', () => ({
    default: () => <p>Existing Docker assistant</p>,
}));
const conversation = {
    binding: 'binding-1',
    id: 'conversation-1',
    model: 'local-model',
    revision: '3',
    turns: [
        {
            answer: 'Paused, identity unverified. Evidence evidence-42. [untrusted link](https://untrusted.invalid) ![untrusted image](https://untrusted.invalid/image)',
            cancel_requested: false,
            id: 'turn-1',
            input: 'Observe status',
            key: 'key-1',
            state: 'completed',
            steps: [
                {
                    delivery: { evidence_ref: 'evidence-42', operation_ref: 'operation-42' },
                    id: 'step-1',
                    state: 'known',
                    tool: 'runtime_status_observe',
                },
            ],
        },
    ],
};
const status = { binding: 'binding-1', enabled: true, model: 'local-model', ready: true };
beforeEach(() => {
    vi.clearAllMocks();
    sessionStorage.clear();
    mocks.get.mockImplementation(async (url: string) =>
        url.endsWith('/urca') ? status : url.endsWith('/conversations') ? [conversation] : conversation,
    );
    mocks.post.mockResolvedValue(conversation);
});
describe('FlowURCAAssistant', () => {
    it('keeps the existing assistant available and selects research explicitly', async () => {
        render(<FlowURCAAssistant />);
        expect(await screen.findByLabelText('Assistant mode')).toHaveValue('existing');
        expect(screen.getByText('Existing Docker assistant')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Assistant mode'), { target: { value: 'urca' } });
        expect(await screen.findByRole('region', { name: 'URCA research conversation' })).toBeInTheDocument();
        expect(screen.queryByText('Existing Docker assistant')).not.toBeInTheDocument();
    });
    it('restores retained answers without submitting work', async () => {
        sessionStorage.setItem('urca-conversation:41', 'conversation-1');
        render(
            <ResearchConversation
                flowId="41"
                status={status}
            />,
        );
        expect(await screen.findByLabelText('Research assistant answer')).toHaveTextContent('identity unverified');
        expect(screen.getByText('Evidence: evidence-42')).toBeInTheDocument();
        expect(screen.queryByRole('link')).not.toBeInTheDocument();
        expect(screen.queryByRole('img')).not.toBeInTheDocument();
        expect(mocks.post).not.toHaveBeenCalled();
    });
    it('retains an uncertain send key and uses it on explicit recovery', async () => {
        sessionStorage.setItem('urca-conversation:41', 'conversation-1');
        mocks.post.mockRejectedValueOnce(new Error('disconnect'));
        render(
            <ResearchConversation
                flowId="41"
                status={status}
            />,
        );
        await screen.findByLabelText('Research assistant answer');
        fireEvent.change(screen.getByLabelText('Research message'), { target: { value: 'Explain the result' } });
        fireEvent.click(screen.getByRole('button', { name: 'Send research message' }));
        await screen.findByRole('alert');
        const first = mocks.post.mock.calls[0]![1];
        expect(first).toMatchObject({ expected_revision: '3', message: 'Explain the result' });
        expect(sessionStorage.getItem('urca-conversation:41:pending:conversation-1')).toContain(first.key);
        fireEvent.click(screen.getByRole('button', { name: 'Recover pending send' }));
        await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(2));
        expect(mocks.post.mock.calls[1]![1]).toEqual(first);
    });
    it('disables continuation after binding changes but keeps history', async () => {
        sessionStorage.setItem('urca-conversation:41', 'conversation-1');
        render(
            <ResearchConversation
                flowId="41"
                status={{ ...status, binding: 'changed' }}
            />,
        );
        await screen.findByLabelText('Research assistant answer');
        fireEvent.change(screen.getByLabelText('Research message'), { target: { value: 'Continue' } });
        expect(screen.getByRole('button', { name: 'Send research message' })).toBeDisabled();
    });
    it('shows the selected static artifact and retained outcomes without submitting analysis', async () => {
        sessionStorage.setItem('urca-conversation:41', 'conversation-1');
        const fileConversation = {
            ...conversation,
            artifact: 'owned-fixture.exe',
            profile_id: 'urca-file-analysis-v1',
            provider: 'REA / headless IDA',
            turns: [
                {
                    ...conversation.turns[0]!,
                    answer: 'Returns value XOR 0x51A1. operation-file evidence-file',
                    steps: [
                        {
                            delivery: {
                                cleanup: 'confirmed',
                                evidence_ref: 'evidence-file',
                                operation_ref: 'operation-file',
                                outcomes: { execution: 'completed', retention: 'saved', semantic: 'succeeded' },
                            },
                            id: 'file-step',
                            state: 'known',
                            tool: 'artifact_inspect',
                        },
                    ],
                },
            ],
        };
        mocks.get.mockImplementation(async (url: string) =>
            url.endsWith('/conversations') ? [fileConversation] : fileConversation,
        );
        render(
            <ResearchConversation
                flowId="41"
                status={{
                    ...status,
                    artifact: 'current-other-file.exe',
                    profile_id: 'urca-file-analysis-v1',
                    provider: 'current-provider',
                }}
            />,
        );
        expect(await screen.findByLabelText('Research assistant answer')).toHaveTextContent('XOR 0x51A1');
        expect(screen.getByLabelText('Selected file analysis')).toHaveTextContent('owned-fixture.exe');
        expect(screen.getByLabelText('Selected file analysis')).toHaveTextContent('REA / headless IDA');
        expect(screen.getByText(/Execution: completed/)).toHaveTextContent('Retention: saved');
        expect(screen.getByText('Analysis cleanup: confirmed')).toBeInTheDocument();
        expect(screen.getByText('Evidence: evidence-file')).toBeInTheDocument();
        expect(mocks.post).not.toHaveBeenCalled();
    });
});
