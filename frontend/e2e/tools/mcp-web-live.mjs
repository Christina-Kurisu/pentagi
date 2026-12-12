import { chromium, expect } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';

const { values } = parseArgs({
    options: {
        'base-url': { type: 'string' },
        chrome: { type: 'string' },
        credentials: { type: 'string' },
        'expected-pid': { type: 'string' },
        flow: { type: 'string' },
        output: { type: 'string' },
        'qualified-model': { default: false, type: 'boolean' },
    },
});
const base = new URL(values['base-url']);

if (
    base.origin !== 'https://127.0.0.1:18443' ||
    !values.credentials ||
    !values.output ||
    !/^[1-9][0-9]*$/.test(values.flow ?? '') ||
    !/^[1-9][0-9]*$/.test(values['expected-pid'] ?? '')
) {
    throw new Error(
        'Select the isolated HTTPS loopback test instance, private credentials/output, flow and expected PID.',
    );
}

const output = path.resolve(values.output);
fs.mkdirSync(output, { mode: 0o700 });
const login = JSON.parse(fs.readFileSync(values.credentials, 'utf8'));
const browser = await chromium.launch({ headless: true, ...(values.chrome ? { executablePath: values.chrome } : {}) });
const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { height: 1000, width: 1450 } });
const page = await context.newPage();
const errors = [];
page.on('pageerror', (error) => errors.push(error.message));

try {
    await page.goto(`${base.origin}/login`);
    await page.getByLabel('Login', { exact: true }).fill(login.mail);
    await page.getByRole('textbox', { exact: true, name: 'Password' }).fill(login.password);
    await page.getByRole('button', { exact: true, name: 'Sign in' }).click();
    await page.waitForURL(/\/flows/, { timeout: 30000 });
    await page.goto(`${base.origin}/flows/${values.flow}`);
    await page.getByRole('tab', { exact: true, name: 'MCP' }).click();
    await page.getByText(/Readiness:/).waitFor();
    const status = await (await page.request.get(`${base.origin}/api/v1/flows/${values.flow}/mcp`)).json();

    if (
        values['qualified-model'] &&
        (status.data.model?.status !== 'ready' ||
            status.data.model.tool_protocol !== 'qualified' ||
            !status.data.model.binding_revision ||
            status.data.model.result_reasoning)
    ) {
        throw new Error(`Expected a qualified local model binding: ${JSON.stringify(status.data.model)}`);
    }

    if (status.data.disclosure !== 'rea_lab') {
        throw new Error('Expected the explicit real lab profile.');
    }

    if (!status.data.readiness.endsWith('_ready')) {
        await page.getByRole('button', { exact: true, name: 'Connect MCP workspace' }).click();
    }

    await page.getByLabel('MCP request mode').selectOption('tool');
    await page.getByLabel('Approved MCP tool').selectOption('observe_debugger_modules');
    await page.getByLabel('MCP JSON arguments').fill('{}');
    await page.getByRole('button', { exact: true, name: 'Call MCP tool' }).click();
    await page.getByLabel('MCP server response').waitFor({ timeout: 30000 });
    const modules = await page.getByLabel('MCP server response').innerText();

    if (
        JSON.parse(modules).raw_name !== 'observe_debugger_modules' ||
        !modules.includes('pentagi-rea-observe-x64.exe')
    ) {
        throw new Error('The real fixture module observation is missing.');
    }

    fs.writeFileSync(path.join(output, 'direct-result.json'), modules, { mode: 0o600 });
    await page.screenshot({ fullPage: true, path: path.join(output, 'direct-tools.png') });
    await page.getByLabel('Execution target').selectOption('mcp');
    const assistant = page.locator('section[aria-label="MCP requests"]').first();
    await assistant.getByLabel('MCP chat request').fill('Read paused debugger status');
    let chatInput;
    page.on('request', (request) => {
        if (request.method() === 'POST' && request.url().endsWith(`/flows/${values.flow}/mcp/requests`)) {
            chatInput = request.postDataJSON();
        }
    });
    const plannedResponse = page.waitForResponse(
        (response) =>
            response.request().method() === 'POST' && response.url().endsWith(`/flows/${values.flow}/mcp/requests`),
        { timeout: 95000 },
    );
    await assistant.getByRole('button', { exact: true, name: 'Send MCP request' }).click();
    const planned = await plannedResponse;

    if (!planned.ok()) {
        throw new Error(`Planned request failed: ${planned.status()}`);
    }

    await assistant.getByLabel('MCP server response').waitFor({ timeout: 95000 });
    await expect(assistant.getByLabel('MCP server response')).toContainText('"raw_name":"observe_debugger_status"', {
        timeout: 10000,
    });
    const statusResult = await assistant.getByLabel('MCP server response').innerText();
    fs.writeFileSync(path.join(output, 'chat-result.json'), statusResult, { mode: 0o600 });

    if (
        JSON.parse(statusResult).raw_name !== 'observe_debugger_status' ||
        !statusResult.includes(values['expected-pid'])
    ) {
        throw new Error('The planned debugger status observation is missing.');
    }

    fs.writeFileSync(path.join(output, 'chat-result.json'), statusResult, { mode: 0o600 });
    await page.screenshot({ fullPage: true, path: path.join(output, 'chat.png') });

    if (errors.length) {
        throw new Error('Browser script errors occurred.');
    }

    let staleBindingDenied = false;

    if (values['qualified-model']) {
        if (!chatInput || chatInput.model_binding !== status.data.model.binding_revision) {
            throw new Error('The browser omitted the qualified model binding.');
        }

        const before = (await (await page.request.get(`${base.origin}/api/v1/flows/${values.flow}/mcp`)).json()).data;
        const denied = await page.request.post(`${base.origin}/api/v1/flows/${values.flow}/mcp/requests`, {
            data: { ...chatInput, model_binding: 'stale-binding', request_id: randomUUID() },
        });
        const after = (await (await page.request.get(`${base.origin}/api/v1/flows/${values.flow}/mcp`)).json()).data;
        staleBindingDenied = denied.status() === 403 && before.total_invocations === after.total_invocations;

        if (!staleBindingDenied) {
            throw new Error('Stale model binding was accepted or dispatched work.');
        }
    }

    const receipt = {
        browser_errors: errors,
        chat_planned_real_status: true,
        direct_real_modules: true,
        planner: values['qualified-model'] ? 'qualified real local model' : 'local deterministic mock',
        ...(values['qualified-model'] ? { model: status.data.model, stale_binding_denied: staleBindingDenied } : {}),
    };
    fs.writeFileSync(path.join(output, 'receipt.json'), `${JSON.stringify(receipt, null, 2)}\n`);
    process.stdout.write(`${JSON.stringify(receipt)}\n`);
} finally {
    await browser.close();
}
