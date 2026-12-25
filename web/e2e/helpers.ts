import AxeBuilder from '@axe-core/playwright';
import { expect, test as base, type Page, type TestInfo } from '@playwright/test';
import { createHmac } from 'node:crypto';

// Every test fails on a script error or on anything the security policy blocked.
export const test = base.extend<{ watch: void }>({
	watch: [
		async ({ page }, use) => {
			const problems: string[] = [];
			page.on('pageerror', (error) => problems.push(String(error)));
			page.on('console', (message) => {
				// Chromium logs the 404 that a test asked for.
				if (message.type() === 'error' && !message.text().startsWith('Failed to load resource'))
					problems.push(message.text());
			});
			await use();
			expect(problems).toEqual([]);
		},
		{ auto: true }
	]
});

/** Waits until scripts run, so that a click is handled by them. */
export async function open(page: Page, path: string) {
	const response = await page.goto(path);
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	return response;
}

export function totp(secret: string, at = Date.now()) {
	const bits = [...secret]
		.map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0'))
		.join('');
	const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
	const counter = Buffer.alloc(8);
	counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
	const mac = createHmac('sha1', key).update(counter).digest();
	const code = (mac.readUInt32BE(mac[19] & 15) & 0x7fffffff) % 1_000_000;
	return String(code).padStart(6, '0');
}

export async function signIn(page: Page, name: string, next = '/') {
	// Tests that run at once share one address, and identity allows it 30 sign-in steps a minute.
	await expect(async () => {
		await page.goto(`/signin?next=${encodeURIComponent(next)}`);
		await page.getByRole('link', { name: 'Continue with GitHub' }).click();
		await page.getByLabel('Sign in as').fill(name, { timeout: 2000 });
	}).toPass({ intervals: [10_000], timeout: 90_000 });
	await page.getByRole('button', { name: 'Continue' }).click();
}

/** Takes a picture of the page and expects it to be accessible and no wider than the screen. */
/** The same in the light and the dark scheme. */
export async function inspectBoth(page: Page, info: TestInfo, name: string) {
	await inspect(page, info, name);
	await page.emulateMedia({ colorScheme: 'dark' });
	await inspect(page, info, `${name}-dark`);
	await page.emulateMedia({ colorScheme: null });
}

export async function inspect(page: Page, info: TestInfo, name: string) {
	await page.evaluate(() => document.fonts.ready);
	// Lazy images below the fold would be missing from the picture.
	for (const image of await page.locator('main img').all()) {
		await image.scrollIntoViewIfNeeded();
		await expect
			.poll(() => image.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0))
			.toBe(true);
	}
	await page.evaluate(() => scrollTo(0, 0));
	await page.screenshot({ path: `test-results/shots/${name}.png`, fullPage: true });
	const { violations } = await new AxeBuilder({ page })
		.withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
		.analyze();
	expect(violations.map((v) => `${name}, ${v.id}: ${v.nodes.map((n) => n.target).join(' | ')}`)).toEqual([]);
	expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
}
