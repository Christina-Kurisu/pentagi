import { chromium, expect } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';
const { values } = parseArgs({
    options: {
        'base-url': { type: 'string' },
        credentials: { type: 'string' },
        output: { type: 'string' },
        root: { type: 'string' },
    },
});

const output = path.resolve(values.output);
fs.mkdirSync(output, { recursive: true });
const login = JSON.parse(fs.readFileSync(values.credentials, 'utf8'));
const browser = await chromium.launch({ executablePath: '/opt/google/chrome/chrome', headless: true });
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { height: 1100, width: 1450 } });
const page = await context.newPage();
const base = values['base-url'];

if (!/^https:\/\/127\.0\.0\.1:[0-9]+$/.test(base)) {
    throw new Error('Select the owned U7 loopback host');
}

const marker = 'PENTAGI_U7_DOCKER_QUALIFIED_20261211';
let flow;

async function graphql(query, variables) {
    const response = await page.request.post(`${base}/api/v1/graphql`, { data: { query, variables } });
    const value = await response.json();

    if (!response.ok() || value.errors?.length) {
        throw new Error(`Owned Docker API failed: ${JSON.stringify(value.errors)}`);
    }

    return value.data;
}

try {
    await page.goto(`${base}/login`);
    await page.getByLabel('Login', { exact: true }).fill(login.mail);
    await page.getByRole('textbox', { exact: true, name: 'Password' }).fill(login.password);
    await page.getByRole('button', { exact: true, name: 'Sign in' }).click();
    await page.waitForURL(/\/flows/, { timeout: 30000 });
    await page.goto(`${base}/flows/new`);
    await page.getByRole('tab', { exact: true, name: 'Assistant' }).click();
    await page
        .getByPlaceholder('What would you like me to help you with?')
        .fill(
            `Use your terminal tool once to execute exactly: printf '${marker}\\n'. Then explain that the command succeeded only after reading its actual output. This is an isolated benign Docker compatibility check. Do not browse, install tools, contact other hosts or delegate to agents.`,
        );
    await page.getByRole('button', { exact: true, name: 'Submit' }).click();
    await page.waitForURL(/\/flows\/\d+/, { timeout: 30000 });
    flow = /\/flows\/(\d+)/.exec(page.url())[1];
    await expect(page.getByLabel('Execution target', { exact: true })).toHaveValue('docker');
    let terminal;
    let answer;
    await expect
        .poll(
            async () => {
                const data = await graphql(
                    'query($id:ID!){assistants(flowId:$id){id status} terminalLogs(flowId:$id){id type text}}',
                    { id: flow },
                );
                const assistant = data.assistants[0];

                if (assistant?.status === 'failed') {
                    throw new Error('Ordinary Docker assistant failed');
                }

                terminal = data.terminalLogs.filter((row) => row.type === 'stdout' && row.text.includes(marker));

                if (!assistant) {
                    return false;
                }

                const detail = await graphql(
                    'query($id:ID!,$assistant:ID!){assistantLogs(flowId:$id,assistantId:$assistant){id type message result}}',
                    { assistant: assistant.id, id: flow },
                );
                answer = detail.assistantLogs.filter(
                    (row) =>
                        ['answer', 'done', 'report'].includes(row.type) &&
                        `${row.message} ${row.result}`.includes(marker),
                );

                return terminal.length > 0 && answer.length > 0 && assistant.status === 'waiting';
            },
            { intervals: [2000], timeout: 600000 },
        )
        .toBe(true);
    await page.screenshot({ fullPage: true, path: path.join(output, 'docker-assistant.png') });
    fs.writeFileSync(
        path.join(output, 'docker.json'),
        JSON.stringify(
            {
                actual_local_model: true,
                answer,
                created_through_existing_assistant_ui: true,
                flow,
                marker,
                passed: true,
                real_docker: true,
                terminal,
            },
            null,
            2,
        ),
    );
    console.log('Existing web/Docker/local-model assistant passed');
} catch (error) {
    await page.screenshot({ fullPage: true, path: path.join(output, 'failure.png') });
    fs.writeFileSync(path.join(output, 'failure-state.txt'), await page.locator('body').innerText());
    throw error;
} finally {
    if (flow) {
        const result = await graphql('mutation($id:ID!){finishFlow(flowId:$id)}', { id: flow });
        fs.writeFileSync(
            path.join(output, 'cleanup.json'),
            JSON.stringify({ finished: true, owned_flow: flow, stop: result.finishFlow }),
        );
    }

    await browser.close();
}
