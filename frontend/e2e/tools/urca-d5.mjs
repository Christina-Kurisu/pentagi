import { chromium, expect } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'vite';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const [phase, base] = process.argv.slice(2);
const dir = process.env.URCA_D5_FIXTURE;

if (phase === 'build') {
    const entry = path.join(dir, 'entry.tsx');
    fs.writeFileSync(
        entry,
        `import React from "react";import {createRoot} from "react-dom/client";import App from "@/features/flows/urca/flow-urca-assistant";createRoot(document.getElementById("app")).render(<App/>);`,
    );
    const modules = {
        '@/features/flows/messages/flow-assistant-messages':
            'export default function Existing(){return "Existing assistant panel"}',
        '@/lib/axios': `async function call(url,method,data){const r=await fetch(url,{method,headers:{"Content-Type":"application/json"},body:JSON.stringify(data)});if(!r.ok)throw Error(String(r.status));return r.json()}export const api={get:u=>call(u,"GET"),post:(u,d)=>call(u,"POST",d)};export const unwrapApiResponse=r=>r.data;`,
        '@/providers/flow-provider': 'export function useFlow(){return {flowId:"41"}}',
    };
    await build({
        build: { outDir: path.join(dir, 'web'), rollupOptions: { input: entry, output: { entryFileNames: 'app.js' } } },
        configFile: false,
        logLevel: 'error',
        resolve: {
            alias: [
                ...Object.keys(modules).map((find, i) => {
                    const replacement = path.join(dir, i + '.js');
                    fs.writeFileSync(replacement, modules[find]);

                    return { find, replacement };
                }),
                { find: '@', replacement: path.join(root, 'src') },
            ],
        },
        root,
    });
} else {
    const browser = await chromium.launch({ executablePath: '/opt/google/chrome/chrome', headless: true });

    try {
        const page = await browser.newPage();
        const errors = [];
        page.on('pageerror', (e) => errors.push(e.message));
        const route = '/flows/41/urca/manual';
        const button = (name) => page.getByRole('button', { name });
        await page.goto(base);
        await expect(page.getByText('Existing assistant panel')).toBeVisible();
        await page.getByLabel('Assistant mode').selectOption('urca');
        await expect(page.getByText(/fixture-a · vm-a/)).toBeVisible();

        if (phase === 'live') {
            const first = await page.request.post(base + route + '/review', { data: {} });
            const review = (await first.json()).data.review;
            await button('Review run').click();
            await expect(button('Confirm one run')).toBeVisible();
            expect((await page.request.post(base + route + '/run', { data: { review } })).status()).toBe(409);
            expect(
                (await page.request.post(base + route + '/run', { data: { procedure: 'forged', review } })).status(),
            ).toBe(400);
            expect(
                (
                    await page.request.post(base + route + '/review', { data: {}, headers: { 'X-Test-View': '1' } })
                ).status(),
            ).toBe(403);
            await page.route('**/manual/run', async (r) => {
                const response = await r.fetch();
                expect(response.status()).toBe(202);
                expect(
                    (await page.request.post(base + route + '/run', { data: r.request().postDataJSON() })).status(),
                ).toBe(409);
                await r.abort();
            });
            await button('Confirm one run').click();
            await expect(page.getByRole('alert')).toContainText('unconfirmed');
            await page.reload();
            await expect(button('Look up run')).toBeVisible();
            await expect(button('Review run')).toBeDisabled();
            await button('Look up run').click();
            await expect(page.getByLabel('Operation details')).toBeVisible();

            if (await button('Look up run').count()) {
                await expect(async () => {
                    await button('Look up run').click({ timeout: 2000 });
                    await expect(page.getByText('Fixture observation')).toBeVisible({ timeout: 1200 });
                }).toPass({ timeout: 10000 });
            }
        } else {
            await expect(page.getByText(/Admission history_only/)).toBeVisible();
            await expect(button('Review run')).toBeDisabled();
            expect((await page.request.post(base + route + '/review', { data: {} })).status()).toBe(409);
            await button(/^View fe-/).click();
        }

        await expect(page.getByText('Fixture observation')).toBeVisible();
        await expect(page.getByText('Synthetic input only')).toBeVisible();
        const receipt = (await page.getByLabel('Operation details').innerText()).match(/fe-[0-9a-f]{64}/)[0];
        const saved = path.join(dir, 'citation');

        if (phase === 'live') {
            fs.writeFileSync(saved, receipt);
        } else {
            expect(receipt).toBe(fs.readFileSync(saved, 'utf8'));
        }

        await page.getByLabel('Assistant mode').selectOption('existing');
        await expect(page.getByText('Existing assistant panel')).toBeVisible();
        expect(errors).toEqual([]);
        console.log('browser', phase, receipt);
    } finally {
        await browser.close();
    }
}
