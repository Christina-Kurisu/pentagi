import { chromium, expect } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';

const { values } = parseArgs({
    options: {
        'base-url': { type: 'string' },
        credentials: { type: 'string' },
        'expected-module': { type: 'string' },
        'expected-pid': { type: 'string' },
        'native-source': { type: 'string' },
        output: { type: 'string' },
        resume: { type: 'string' },
    },
});

if (!values.credentials || !values.output) {
    throw new Error('Select the owned U7 credentials and evidence directory');
}

const output = path.resolve(values.output);
fs.mkdirSync(output, { recursive: true });
const login = JSON.parse(fs.readFileSync(values.credentials, 'utf8'));
const browser = await chromium.launch({ executablePath: '/opt/google/chrome/chrome', headless: true });
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { height: 1100, width: 1450 } });
const page = await context.newPage();
const errors = [];
page.on('pageerror', (e) => errors.push(e.message));
const base = values['base-url'];

if (
    !/^https:\/\/127\.0\.0\.1:[0-9]+$/.test(base) ||
    !['actual_x64dbg', 'counted_fixture'].includes(values['native-source']) ||
    !values['expected-module']
) {
    throw new Error('Select an explicit U7 loopback and evidence profile');
}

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

    if (!values.resume && (!status.ready || status.role !== 'assistant' || status.model !== 'local-model')) {
        throw new Error(`Research readiness failed: ${JSON.stringify(status)}`);
    }

    if (values.resume) {
        await page.getByLabel('Research conversation', { exact: true }).selectOption(values.resume);
        await expect(page.getByLabel('Research assistant answer')).toHaveCount(2, { timeout: 15000 });
        const known = (await (await page.request.get(`${api}/conversations/${values.resume}`)).json()).data;

        if (known.turns.length !== 2 || known.turns.some((turn) => turn.state !== 'completed')) {
            throw new Error('Historical conversation changed after adoption');
        }

        fs.writeFileSync(path.join(output, 'history.json'), JSON.stringify(known, null, 2));
        await page.screenshot({ fullPage: true, path: path.join(output, 'history.png') });
        console.log('U7 historical UI readable without sending a turn');
        await context.close();
        await browser.close();
        process.exit(0);
    }

    await page.getByRole('button', { exact: true, name: 'New research conversation' }).click();
    await expect(page.getByLabel('Research conversation', { exact: true })).not.toHaveValue('', { timeout: 15000 });
    const id = await page.getByLabel('Research conversation', { exact: true }).inputValue();
    await page
        .getByLabel('Research message')
        .fill(
            'Observe the current debugger status and loaded modules. Answer in at most 180 words: process ID, state, module names, and native identity and inventory coverage limitations. Cite each operation and evidence reference once. Do not reproduce raw records or addresses.',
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
        !answer.includes(values['expected-module']) ||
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
            'Using only the preceding retained results, explain in at most 120 words why the process identity and module inventory are not fully verified. Do not perform any new observations. Cite the earlier evidence.',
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
                native_source: values['native-source'],
                originating_role: 'assistant',
                passed: true,
                refreshed_during_running_turn: true,
                retained_follow_up_without_reobserve: true,
                revision_denial: stale.status(),
                schema_profile: 'urca-u2-first-representation-v1',
                web_model_gateway_urca_provider_model_answer: true,
            },
            null,
            2,
        ),
    );
    console.log('U7 packaged host/model/composition round trip passed');
} catch (error) {
    await page.screenshot({ fullPage: true, path: path.join(output, 'failure.png') });
    fs.writeFileSync(path.join(output, 'failure-state.txt'), await page.locator('body').innerText());
    throw error;
} finally {
    await browser.close();
}
