import { chromium, expect } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';

const { values } = parseArgs({
    options: { credentials: { type: 'string' }, 'expected-pid': { type: 'string' }, output: { type: 'string' } },
});

if (!values.credentials || !values.output) {
    throw new Error('Select the owned U6 credentials and evidence directory');
}

const output = path.resolve(values.output);
fs.mkdirSync(output, { recursive: true });
const login = JSON.parse(fs.readFileSync(values.credentials, 'utf8'));
const browser = await chromium.launch({ executablePath: '/opt/google/chrome/chrome', headless: true });
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { height: 1100, width: 1450 } });
const page = await context.newPage();
const errors = [];
page.on('pageerror', (e) => errors.push(e.message));
const base = 'https://127.0.0.1:19443';
const api = `${base}/api/v1/flows/95001/urca`;

try {
    await page.goto(`${base}/login`);
    await page.getByLabel('Login', { exact: true }).fill(login.mail);
    await page.getByRole('textbox', { exact: true, name: 'Password' }).fill(login.password);
    await page.getByRole('button', { exact: true, name: 'Sign in' }).click();
    await page.waitForURL(/\/flows/, { timeout: 30000 });
    await page.goto(`${base}/flows/95001`);
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await page.getByLabel('Assistant mode').selectOption('urca');
    const status = (await (await page.request.get(api)).json()).data;

    if (!status.ready || status.role !== 'assistant' || status.model !== 'local-model') {
        throw new Error(`Research readiness failed: ${JSON.stringify(status)}`);
    }

    await page.getByRole('button', { exact: true, name: 'New research conversation' }).click();
    await expect(page.getByLabel('Research conversation', { exact: true })).not.toHaveValue('', { timeout: 15000 });
    const id = await page.getByLabel('Research conversation', { exact: true }).inputValue();
    await page
        .getByLabel('Research message')
        .fill(
            'Observe the current debugger status and loaded modules, then explain the process ID, state, module names and evidence. Clearly state native identity and inventory coverage limitations.',
        );
    await page.getByRole('button', { exact: true, name: 'Send research message' }).click();
    await expect(page.getByText(/Turn: (queued|running)/)).toBeVisible({ timeout: 10000 });
    await page.reload();
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await expect(page.getByLabel('Assistant mode')).toHaveValue('urca');
    await expect(page.getByLabel('Research conversation', { exact: true })).toHaveValue(id, { timeout: 15000 });
    await expect
        .poll(
            async () => {
                const value = (await (await page.request.get(`${api}/conversations/${id}`)).json()).data;
                const turn = value.turns[0];

                if (turn && !['completed', 'queued', 'running'].includes(turn.state)) {
                    throw new Error(`Research turn stopped: ${turn.state}: ${turn.error}`);
                }

                return turn?.state;
            },
            { intervals: [1500], timeout: 190000 },
        )
        .toBe('completed');
    await expect(page.getByLabel('Research assistant answer')).toBeVisible();
    const answer = await page.getByLabel('Research assistant answer').innerText();
    const first = (await (await page.request.get(`${api}/conversations/${id}`)).json()).data;
    fs.writeFileSync(path.join(output, 'first-turn.json'), JSON.stringify(first, null, 2));
    fs.writeFileSync(path.join(output, 'answer.txt'), answer);
    await page.screenshot({ fullPage: true, path: path.join(output, 'research-answer.png') });
    const turn = first.turns[0];

    if (
        turn.state !== 'completed' ||
        !answer.includes(values['expected-pid']) ||
        !answer.toLowerCase().includes('paused') ||
        !answer.includes('pentagi-rea-observe-x64.exe') ||
        !answer.toLowerCase().includes('unverified') ||
        !/unknown|partial|incomplete/i.test(answer)
    ) {
        throw new Error('Real model answer did not explain actual facts and limitations');
    }

    for (const alias of ['runtime_status_observe', 'runtime_modules_observe']) {
        if (!turn.steps.some((s) => s.tool === alias && s.state === 'known')) {
            throw new Error('Model did not obtain both required observations');
        }
    }

    for (const step of turn.steps) {
        if (!answer.includes(step.delivery.operation_ref) || !answer.includes(step.delivery.evidence_ref)) {
            throw new Error('Final answer did not cite the actual operation and evidence references');
        }
    }

    await page
        .getByLabel('Research message')
        .fill(
            'Using only the preceding retained results, explain why the process identity and module inventory are not fully verified. Do not perform any new observations. Cite the earlier evidence.',
        );
    await page.getByRole('button', { exact: true, name: 'Send research message' }).click();
    await expect(page.getByLabel('Research assistant answer')).toHaveCount(2, { timeout: 190000 });
    const followup = (await (await page.request.get(`${api}/conversations/${id}`)).json()).data;

    if (
        followup.turns[1].state !== 'completed' ||
        followup.turns[1].steps.length !== 0 ||
        !followup.turns[1].answer.toLowerCase().includes('unverified')
    ) {
        throw new Error('Retained-context follow-up failed or reobserved');
    }

    fs.writeFileSync(path.join(output, 'follow-up.json'), JSON.stringify(followup, null, 2));
    await page.screenshot({ fullPage: true, path: path.join(output, 'follow-up.png') });
    const stale = await page.request.post(`${api}/conversations/${id}/turns`, {
        data: { expected_revision: '1', key: randomUUID(), message: 'stale send' },
    });
    const foreign = await page.request.get(`${base}/api/v1/flows/95002/urca/conversations/${id}`);
    const forged = await page.request.post(`${api}/conversations/${id}/turns`, {
        data: {
            endpoint: 'http://unapproved/',
            expected_revision: followup.revision,
            key: randomUUID(),
            message: 'forged',
        },
    });

    if (stale.status() !== 409 || foreign.status() !== 403 || forged.status() !== 400) {
        throw new Error('Authenticated revision/flow/body gates failed');
    }

    await page.getByLabel('Assistant mode').selectOption('existing');
    await expect(page.getByLabel('Execution target')).toHaveValue('docker');

    if (errors.length) {
        throw new Error(`Browser errors: ${JSON.stringify(errors)}`);
    }

    fs.writeFileSync(
        path.join(output, 'browser.json'),
        JSON.stringify(
            {
                actual_native_pid: values['expected-pid'],
                browser_errors: errors,
                caller_endpoint_denial: forged.status(),
                conversation: id,
                cross_flow_denial: foreign.status(),
                existing_docker_selector: true,
                mixed_realization: true,
                native_identity: 'unverified',
                originating_role: 'assistant',
                passed: true,
                refreshed_during_running_turn: true,
                retained_follow_up_without_reobserve: true,
                revision_denial: stale.status(),
                schema_profile: 'urca-u2-first-representation-v1',
                web_model_gateway_urca_rea_native_model_answer: true,
            },
            null,
            2,
        ),
    );
    console.log('U6 unchanged host/model/composed-native round trip passed');
} catch (error) {
    await page.screenshot({ fullPage: true, path: path.join(output, 'failure.png') });
    fs.writeFileSync(path.join(output, 'failure-state.txt'), await page.locator('body').innerText());
    throw error;
} finally {
    await browser.close();
}
