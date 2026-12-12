import { chromium, expect } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';

const { values } = parseArgs({ options: { output: { type: 'string' }, root: { type: 'string' } } });

if (!values.root || !values.output) {
    throw new Error('Select the owned R3 private lab and a new private output directory');
}

const root = path.resolve(values.root);
const output = path.resolve(values.output);
fs.mkdirSync(output, { mode: 0o700 });
const lab = JSON.parse(fs.readFileSync(path.join(root, 'lab.json'), 'utf8'));
const login = JSON.parse(fs.readFileSync(path.join(root, 'login.json'), 'utf8'));
const browser = await chromium.launch({ executablePath: '/opt/google/chrome/chrome', headless: true });
const context = await browser.newContext({ viewport: { height: 1200, width: 1500 } });
const page = await context.newPage();
const errors = [];
page.on('pageerror', (error) => errors.push(error.message));
const base = lab.web;
const api = `${base}/api/v1/flows/96001/urca`;

const read = async (url) => {
    const response = await page.request.get(url);

    expect(response.status()).toBe(200);

    return (await response.json()).data;
};

const save = (name, value) =>
    fs.writeFileSync(path.join(output, name), JSON.stringify(value, null, 2), { mode: 0o600 });

try {
    await page.goto(`${base}/login`);
    await page.getByLabel('Login', { exact: true }).fill(login.mail);
    await page.getByRole('textbox', { exact: true, name: 'Password' }).fill(login.password);
    await page.getByRole('button', { exact: true, name: 'Sign in' }).click();
    await page.waitForURL(/\/flows/, { timeout: 30000 });
    await page.goto(`${base}/flows/96001`);
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await page.getByLabel('Assistant mode').selectOption('urca');
    const status = await read(api);

    expect(status.ready).toBe(true);
    expect(status.profile_id).toBe('urca-file-analysis-v1');
    expect(status.artifact).toBe('pentagi-rea-observe-x64.exe');
    expect(status.provider).toBe('Windows REA / headless IDA');
    expect(status.model).toBe(lab.model);
    await expect(page.getByLabel('Selected file analysis')).toContainText('pentagi-rea-observe-x64.exe');
    await page.getByRole('button', { exact: true, name: 'New research conversation' }).click();
    await expect(page.getByLabel('Research conversation', { exact: true })).not.toHaveValue('', { timeout: 15000 });
    const id = await page.getByLabel('Research conversation', { exact: true }).inputValue();
    await page
        .getByLabel('Research message')
        .fill(
            'Analyze FixtureProbe in the selected VM-local executable. Explain what the function returns, cite the actual operation and evidence, and state the analysis limitations.',
        );
    await page.getByRole('button', { exact: true, name: 'Send research message' }).click();
    await expect(page.getByText(/Turn: (queued|running)/)).toBeVisible({ timeout: 10000 });
    await page.reload();
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await expect(page.getByLabel('Assistant mode')).toHaveValue('urca');
    await expect(page.getByLabel('Research conversation', { exact: true })).toHaveValue(id, { timeout: 15000 });

    const waitForTurn = async (index) => {
        await expect
            .poll(
                async () => {
                    const conversation = await read(`${api}/conversations/${id}`);
                    const turn = conversation.turns[index];

                    if (turn && !['completed', 'queued', 'running'].includes(turn.state)) {
                        save('stopped-turn.json', conversation);
                        throw new Error(`Research turn stopped: ${turn.state}: ${turn.error}`);
                    }

                    return turn?.state;
                },
                { intervals: [1000], timeout: 470000 },
            )
            .toBe('completed');

        return read(`${api}/conversations/${id}`);
    };

    const first = await waitForTurn(0);
    const turn = first.turns[0];
    expect(turn.steps).toHaveLength(1);
    const step = turn.steps[0];
    expect(step.tool).toBe('artifact_inspect');
    expect(step.state).toBe('known');
    expect(step.operation.outcomes.execution).toBe('completed');
    expect(step.operation.outcomes.semantic).toBe('succeeded');
    expect(step.operation.outcomes.retention).toBe('saved');
    expect(step.operation.cleanup).toBe('confirmed');
    expect(step.operation.result.artifact_sha256).toBe(
        '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1',
    );
    expect(step.operation.result.pseudocode).toMatch(/return\s+a1\s*\^\s*0x51A1u\s*;/);
    expect(turn.answer).toMatch(/0x51a1/i);
    expect(turn.answer).toMatch(/xor|exclusive.or|\^/i);
    expect(turn.answer).toContain(step.operation.operation_ref);
    expect(turn.answer).toContain(step.operation.evidence_ref);
    expect(turn.answer).toMatch(/unknown|unavailable|incomplete|limited/i);
    expect(first.profile_id).toBe('urca-file-analysis-v1');
    expect(first.turns.every((item) => item.messages === null || item.messages === undefined)).toBe(true);
    await expect(page.getByLabel('Research assistant answer')).toHaveCount(1);
    await expect(page.getByText('Analysis cleanup: confirmed')).toBeVisible();
    save('first-turn.json', first);
    save('status.json', status);
    await page.screenshot({ fullPage: true, path: path.join(output, 'analysis-answer.png') });
    await page
        .getByLabel('Research message')
        .fill(
            'Using only the preceding retained result, explain the function result again and why its relationship coverage is limited. Do not perform new analysis. Cite the earlier operation and evidence.',
        );
    await page.getByRole('button', { exact: true, name: 'Send research message' }).click();
    const followup = await waitForTurn(1);
    expect(followup.turns[1].steps).toHaveLength(0);
    expect(followup.turns[1].answer).toMatch(/0x51a1/i);
    expect(followup.turns[1].answer).toContain(step.operation.operation_ref);
    expect(followup.turns[1].answer).toContain(step.operation.evidence_ref);
    save('follow-up.json', followup);
    await expect(page.getByLabel('Research assistant answer')).toHaveCount(2);
    await page.reload();
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await expect(page.getByLabel('Research assistant answer')).toHaveCount(2, { timeout: 15000 });
    const refreshed = await read(`${api}/conversations/${id}`);
    expect(refreshed.turns.map((item) => item.steps.length)).toEqual([1, 0]);
    expect(refreshed.turns[0].steps[0].operation.evidence_ref).toBe(step.operation.evidence_ref);
    await page.screenshot({ fullPage: true, path: path.join(output, 'retained-follow-up.png') });
    const stale = await page.request.post(`${api}/conversations/${id}/turns`, {
        data: { expected_revision: '1', key: randomUUID(), message: 'stale intent' },
    });
    const foreign = await page.request.get(`${base}/api/v1/flows/96002/urca/conversations/${id}`);
    const forged = await page.request.post(`${api}/conversations/${id}/turns`, {
        data: {
            endpoint: 'http://unapproved/',
            expected_revision: refreshed.revision,
            key: randomUUID(),
            message: 'forged selection',
        },
    });
    expect(stale.status()).toBe(409);
    expect(foreign.status()).toBe(403);
    expect(forged.status()).toBe(400);
    await page.getByLabel('Assistant mode').selectOption('existing');
    await expect(page.getByLabel('Execution target')).toHaveValue('docker');
    expect(errors).toEqual([]);
    save('browser.json', {
        actual_browser_model_gateway_domain_vm_ida_answer: true,
        artifact_sha256: step.operation.result.artifact_sha256,
        browser_errors: errors,
        caller_endpoint_refused: forged.status(),
        cleanup: 'confirmed',
        conversation: id,
        cross_flow_refused: foreign.status(),
        evidence_ref: step.operation.evidence_ref,
        model: lab.model,
        no_private_reasoning_returned: true,
        operation_ref: step.operation.operation_ref,
        ordinary_docker_selector_preserved: true,
        passed: true,
        profile_id: 'urca-file-analysis-v1',
        refresh_preserves_evidence: true,
        refreshed_during_active_turn: true,
        retained_follow_up_without_analysis: true,
        source_evidence_id: step.operation.result.source_evidence_id,
        stale_revision_refused: stale.status(),
        verified_fact: '32-bit argument XOR 0x51a1',
    });
    console.log('Real R3 browser/model/gateway/VM analysis and retained follow-up passed');
} catch (error) {
    await page.screenshot({ fullPage: true, path: path.join(output, 'failure.png') });
    fs.writeFileSync(path.join(output, 'failure-state.txt'), await page.locator('body').innerText(), { mode: 0o600 });
    throw error;
} finally {
    await browser.close();
}
