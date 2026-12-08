import type { MCPState } from '../../../src/providers/mcp-provider';

import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { flowTabsCassette } from '../../mocks/cassettes/flows.ts';

const state: MCPState = {
    bound: true,
    cleanup_required: true,
    disclosure: 'local_mock',
    enabled: true,
    generation: '18446744073709551615',
    halt_requested: false,
    history_truncated: false,
    instance_id: 'Synthetic instance',
    local_close_done: false,
    log_states: [
        {
            call_id: 'call-investigation',
            complete: true,
            generation: '1',
            model_name: 'fixture',
            native_log: 'consistent',
            outcome: 'reply_received',
            result_retained: true,
            semantic: 'reply',
            toolcall_id: '37',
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
    workspace_id: 'Synthetic workspace',
};
const success = (data: MCPState) => ({ data, status: 'success' });
const raw =
    '{"untrusted":true,"result":{"address":18446744073709551615},"workflow_report":{"status":"partial","scope":"synthetic-fixture-only","conclusion":"<img src=x onerror=alert(1)>"}}';

test.describe('owned MCP investigation controls', { tag: '@flows' }, () => {
    test.use({
        cassette: flowTabsCassette({
            rest: {
                'GET /api/v1/flows/5/mcp': [
                    { body: success(state) },
                    {
                        body: success({ ...state, halt_requested: true, local_close_done: true, readiness: 'halted' }),
                        whenFlag: 'mcp-halted',
                    },
                ],
                'GET /api/v1/flows/5/mcp/results/call-investigation': [
                    { body: raw, contentType: 'application/json', querySubset: { generation: '1' } },
                ],
                'POST /api/v1/flows/5/mcp/halt': [
                    {
                        body: success(state),
                        bodySubset: { generation: '18446744073709551615', policy_revision: '2' },
                        setFlag: 'mcp-halted',
                    },
                ],
                'POST /api/v1/flows/5/mcp/investigate': [
                    { body: success(state), bodySubset: { generation: '18446744073709551615', policy_revision: '2' } },
                ],
            },
        }),
    });

    test('sends an investigation key and displays exact untrusted report bytes', async ({ page, pageErrorLog }) => {
        await page.goto('/flows/5');
        await page.getByRole('tab', { exact: true, name: 'MCP' }).click();
        const panel = page.getByRole('region', { name: 'MCP workspace' });
        const request = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/mcp/investigate'));
        await panel.getByRole('button', { name: 'Run mock investigation' }).click();
        const body = (await request).postDataJSON() as Record<string, unknown>;
        expect(body).toMatchObject({ generation: '18446744073709551615', policy_revision: '2' });
        expect(body.request_id).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/);
        await panel.getByRole('button', { name: 'View retained result' }).click();
        await expect(panel.locator('pre')).toHaveText(raw);
        await expect(panel.locator('img')).toHaveCount(0);
        await expect(panel.getByText('Native readiness: unverified. Remote cancellation: unconfirmed.')).toBeVisible();
        expectCleanPage(pageErrorLog);
    });

    test('halts further work without asserting remote cancellation', async ({ page, pageErrorLog }) => {
        await page.goto('/flows/5');
        await page.getByRole('tab', { exact: true, name: 'MCP' }).click();
        const panel = page.getByRole('region', { name: 'MCP workspace' });
        await panel.getByRole('button', { name: 'Halt MCP' }).click();
        await expect(panel.getByRole('button', { name: 'Run mock investigation' })).toBeDisabled();
        await expect(panel.getByRole('button', { name: 'Halt MCP' })).toBeDisabled();
        await expect(panel.getByText('Native readiness: unverified. Remote cancellation: unconfirmed.')).toBeVisible();
        expectCleanPage(pageErrorLog);
    });

    test('reuses an unconfirmed delivery key across a full page reload', async ({ page, pageErrorLog }) => {
        const identities: string[] = [];
        await page.route('**/api/v1/flows/5/mcp/investigate', async (route) => {
            const body = route.request().postDataJSON() as { request_id: string };
            identities.push(body.request_id);
            await route.fulfill({
                json: identities.length === 1 ? { status: 'error' } : success(state),
                status: identities.length === 1 ? 503 : 200,
            });
        });
        await page.goto('/flows/5');
        await page.getByRole('tab', { exact: true, name: 'MCP' }).click();
        await page.getByRole('button', { name: 'Run mock investigation' }).click();
        await expect(page.getByRole('alert')).toContainText('Delivery was not confirmed');
        await page.reload();
        await page.getByRole('tab', { exact: true, name: 'MCP' }).click();
        await expect(page.getByRole('alert')).toContainText('Delivery was not confirmed');
        await page.getByRole('button', { name: 'Run mock investigation' }).click();
        await expect.poll(() => identities.length).toBe(2);
        expect(identities[1]).toBe(identities[0]);
        await expect(page.getByRole('button', { name: 'Run mock investigation' })).toBeEnabled();
        await page.getByRole('button', { name: 'Run mock investigation' }).click();
        await expect.poll(() => identities.length).toBe(3);
        expect(identities[2]).not.toBe(identities[0]);
        expect(pageErrorLog.pageErrors).toEqual([]);
        expect(pageErrorLog.consoleErrors).toEqual([expect.stringContaining('503')]);
    });
});
