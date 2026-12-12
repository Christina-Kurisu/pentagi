import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';

import ManualResearch from './manual-research';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/lib/axios', () => ({ api: mocks, unwrapApiResponse: (value: unknown) => value }));
const project = {
    artifact: 'fixture',
    assistance: 'configured',
    can_run: true,
    procedure: 'FixtureProbe',
    project: { Context: {} },
    provider: 'local',
    runs: [{ evidence: 'fe-one', id: 'one', state: 'terminal' }],
};
const observation = {
    Facts: { pseudocode: 'Saved observation' },
    Operation: { outcomes: {}, phase: 'terminal' },
    Ref: { Conversation: '', Evidence: 'fe-one', Operation: 'fo-one', Scope: 'scope' },
    Validity: 'historical',
};
beforeEach(() => {
    vi.resetAllMocks();
    mocks.get.mockImplementation(async (path: string) => (path.endsWith('/runs/one') ? observation : project));
});

const select = async () => {
    render(<ManualResearch flowId="41" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Assisted' }));
    fireEvent.click(screen.getByRole('button', { name: /View fe-one/ }));
    await screen.findByText('Saved observation');
};

it('keeps manual review available without an inference binding', async () => {
    mocks.get.mockResolvedValue({ ...project, assistance: 'binding_unavailable' });
    render(<ManualResearch flowId="41" />);
    expect(await screen.findByRole('button', { name: 'Assisted' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Delegated' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Review run' })).toBeEnabled();
    expect(mocks.post).not.toHaveBeenCalled();
});
it('requests just the selected observation and leaves suggestions for separate review', async () => {
    mocks.post.mockResolvedValue({ answer: '[review](https://invalid.example)', citation: 'fe-one', proposal: true });
    await select();
    expect(mocks.post).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText('Question about this record'), { target: { value: 'What was recorded?' } });
    fireEvent.click(screen.getByRole('button', { name: 'Ask' }));
    expect(await screen.findByText(/Proposal only/)).toHaveTextContent('FixtureProbe in fixture with local');
    expect(screen.getByText(/Source · fe-one/)).toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Confirm one run' })).not.toBeInTheDocument();
    expect(mocks.post).toHaveBeenCalledTimes(1);
    expect(mocks.post.mock.calls[0]?.slice(0, 2)).toEqual([
        '/flows/41/urca/manual/assist',
        {
            conversation: '',
            evidence: 'fe-one',
            mode: 'ask',
            operation: 'fo-one',
            question: 'What was recorded?',
            run: 'one',
            scope: 'scope',
        },
    ]);
});
it('cancels a single explanation and preserves the observation through an outage', async () => {
    mocks.post
        .mockImplementationOnce(
            (_url: string, _body: unknown, { signal }: { signal: AbortSignal }) =>
                new Promise((_resolve, reject) => signal.addEventListener('abort', () => reject(new Error('aborted')))),
        )
        .mockRejectedValueOnce(new Error('offline'));
    await select();
    fireEvent.click(screen.getByRole('button', { name: 'Explain' }));
    expect(screen.getByRole('button', { name: 'Explain' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel explanation' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('cancelled');
    fireEvent.click(screen.getByRole('button', { name: 'Explain' }));
    await screen.findByText(/No verified answer/);
    fireEvent.click(screen.getByRole('button', { name: 'Manual' }));
    expect(screen.getByText('Saved observation')).toBeInTheDocument();
    expect(mocks.post).toHaveBeenCalledTimes(2);
});

it('uses the selected token budget and labels an incomplete observation', async () => {
    mocks.get.mockImplementation(async (path: string) =>
        path.endsWith('/runs/one')
            ? observation
            : {
                  ...project,
                  budget: {
                      context_tokens: 65536,
                      input_tokens: 16384,
                      max_input_tokens: 57344,
                      output_tokens: 4096,
                      timeout_seconds: 240,
                  },
              },
    );
    mocks.post.mockResolvedValue({ answer: 'Observation', citation: 'fe-one', input_tokens: 14933, partial: true });
    await select();
    const toggle = screen.getByRole('checkbox', { name: /larger excerpt/ });
    expect(toggle).not.toBeChecked();
    fireEvent.click(screen.getByRole('button', { name: 'Explain' }));
    expect(await screen.findByText(/Only the beginning/)).toBeInTheDocument();
    expect(mocks.post.mock.calls[0]?.[1]).not.toHaveProperty('extended');
    expect(mocks.post.mock.calls[0]?.[2]).toMatchObject({ timeout: 250000 });
    fireEvent.click(toggle);
    expect(screen.getByText(/Input limit 57344/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Explain' }));
    await screen.findByText(/Rendered input/);
    expect(mocks.post.mock.calls[1]?.[1]).toMatchObject({ extended: true });
});
