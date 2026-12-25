import AxeBuilder from '@axe-core/playwright';
import { expect, test as base, type Page } from '@playwright/test';
import { createHash, createHmac } from 'node:crypto';
import { readFile } from 'node:fs/promises';

const { SLUG = '', DRAFT_SLUG = '', SHA512 = '', ADMIN = '', CREATOR = '', TOTP_SECRET = '' } = process.env;
const project = `/projects/${SLUG}`;
const pages = {
	home: '/',
	search: '/search',
	'search-filtered': '/search?type=mod&loader=fabric&game_version=1.21.4',
	'search-empty': '/search?q=zzzz&loader=spigot&game_version=1.8.9',
	'search-invalid': '/search?game_version=!',
	project,
	versions: `${project}/versions`,
	gallery: `${project}/gallery`,
	dependencies: `${project}/dependencies`,
	download: `${project}/download`,
	'download-none': `${project}/download?loader=paper&game_version=1.8.9`,
	'not-found': '/projects/there-is-no-such-project',
	signin: '/signin',
	terms: '/legal/terms',
	privacy: '/legal/privacy',
	'content-rules': '/legal/content-rules'
};

// Every test fails on a script error or on anything the security policy blocked.
const test = base.extend<{ watch: void }>({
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
async function open(page: Page, path: string) {
	const response = await page.goto(path);
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	return response;
}

function totp(at = Date.now()) {
	const bits = [...TOTP_SECRET]
		.map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0'))
		.join('');
	const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
	const counter = Buffer.alloc(8);
	counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
	const mac = createHmac('sha1', key).update(counter).digest();
	const code = (mac.readUInt32BE(mac[19] & 15) & 0x7fffffff) % 1_000_000;
	return String(code).padStart(6, '0');
}

async function signIn(page: Page, name: string, next = '/') {
	await page.goto(`/signin?next=${encodeURIComponent(next)}`);
	await page.getByRole('link', { name: 'Continue with GitHub' }).click();
	await page.getByLabel('Sign in as').fill(name);
	await page.getByRole('button', { name: 'Continue' }).click();
}

test('search with filters, open the project, download the matching file', async ({ page }) => {
	await open(page, '/');
	await page.getByRole('main').getByLabel('Search projects').fill('deep dread');
	await page.getByRole('main').getByRole('button', { name: 'Search' }).click();
	await page.waitForURL('**/search?q=deep+dread');
	// Changing a filter is enough; focus stays on it.
	await page.getByLabel('Loader').selectOption('fabric');
	await page.waitForURL(/loader=fabric/);
	await page.getByLabel('Minecraft version').fill('1.21.4');
	await page.getByLabel('Minecraft version').press('Enter');
	await page.waitForURL(/game_version=1\.21\.4/);
	await page.locator(`a[href^="${project}?"]`).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Deep Dread');
	await page.getByRole('link', { name: 'Download' }).click();

	await expect(page.getByLabel('Minecraft version')).toHaveValue('1.21.4');
	await expect(page.getByRole('heading', { name: '1.0.0' })).toBeVisible();
	await expect(page.getByText('No known threats found')).toBeVisible();
	await expect(page.getByText(SHA512)).toBeVisible();
	const started = page.waitForEvent('download');
	await page.getByRole('link', { name: 'Download mod.jar' }).click();
	const download = await started;
	expect(download.suggestedFilename()).toBe('mod.jar');
	const file = await readFile(await download.path());
	expect(createHash('sha512').update(file).digest('hex')).toBe(SHA512);
	await expect(page.getByText('mod.jar is on its way')).toBeVisible();
});

test('another loader offers another file, or says there is none', async ({ page }) => {
	await open(page, `${project}/download`);
	await page.getByLabel('Loader').selectOption('forge');
	await expect(page.getByRole('heading', { name: '0.9.0' })).toBeVisible();
	await page.goto(pages['download-none']);
	await expect(
		page.getByRole('heading', { name: 'No version for paper and Minecraft 1.8.9', exact: false })
	).toBeVisible();
});

test('a wrong version is announced', async ({ page }) => {
	await open(page, '/search');
	await page.getByLabel('Minecraft version').fill('!');
	await page.getByLabel('Minecraft version').press('Enter');
	await page.waitForURL(/game_version=/);
	await expect(page.getByRole('main').getByRole('status')).toHaveText('Write a version such as 1.21.4');
});

test('results continue on the next page', async ({ page }) => {
	await open(page, '/search?sort=updated');
	const titles = page.getByRole('main').getByRole('listitem').getByRole('link');
	const first = await titles.evaluateAll((links) => links.map((a) => a.getAttribute('href')));
	expect(first).toHaveLength(20);
	await page.getByRole('link', { name: 'Next page' }).click();
	await page.waitForURL(/cursor=/);
	const second = await titles.evaluateAll((links) => links.map((a) => a.getAttribute('href')));
	expect(second.length).toBeGreaterThan(0);
	expect(first.filter((href) => second.includes(href))).toEqual([]);
	await page.getByRole('link', { name: 'First page' }).click();
	await expect(titles.first()).toHaveAttribute('href', first[0]!);
});

test.describe('without JavaScript', () => {
	test.use({ javaScriptEnabled: false });
	test('search, read and download', async ({ page, viewport }) => {
		await page.goto('/');
		if (viewport!.width < 960) await page.getByRole('button', { name: 'Menu' }).click();
		await page
			.getByRole('navigation', { name: 'Main' })
			.getByRole('link', { name: 'Mods', exact: true })
			.click();
		await page.getByLabel('Loader').selectOption('fabric');
		await page.getByRole('main').getByLabel('Search projects').fill('deep dread');
		await page.getByRole('button', { name: 'Search' }).click();
		await expect(page).toHaveURL(/type=mod.*loader=fabric/);
		await page.locator(`a[href^="${project}?"]`).click();
		await expect(page.getByRole('heading', { name: 'What it does' })).toBeVisible();
		await page.getByRole('link', { name: 'Versions', exact: true }).click();
		await expect(page.getByRole('row')).toHaveCount(4);
		await page.getByRole('link', { name: '1.0.0', exact: true }).click();
		const started = page.waitForEvent('download');
		await page.getByRole('link', { name: 'Download mod.jar' }).click();
		expect((await started).suggestedFilename()).toBe('mod.jar');
	});
});

test('what authors write cannot run or load anything', async ({ page }) => {
	const response = await open(page, project);
	const policy = response!.headers()['content-security-policy'];
	expect(policy).toMatch(/script-src 'self' 'nonce-[^']+';/);
	expect(policy).not.toMatch(/unsafe-(inline|eval)/);
	expect(await page.evaluate(() => 'pwned' in window)).toBe(false);
	await expect(page.locator('.prose :is(img, script)')).toHaveCount(0);
	await expect(page.getByRole('link', { name: 'Screenshot' })).toHaveAttribute('rel', /nofollow/);
});

test('images come resized from signed addresses only', async ({ page, request }) => {
	await open(page, `${project}/gallery`);
	const image = page.getByRole('main').getByRole('listitem').getByRole('img').first();
	await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(640);
	const webp = (await image.getAttribute('src'))!;
	const avif = (await page.locator('main li source').first().getAttribute('srcset'))!;
	expect((await request.get(webp)).headers()['content-type']).toBe('image/webp');
	expect((await request.get(avif)).headers()['content-type']).toBe('image/avif');
	expect((await request.get(webp.replace('640:360', '641:360'))).status()).toBe(403);
	expect((await request.get(webp.replace(/(\/\/[^/]+)\/[^/]+/, '$1/insecure'))).status()).toBe(403);

	await image.click();
	const dialog = page.getByRole('dialog', { name: 'Image 1 of 3 for Deep Dread' });
	await expect(dialog).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(dialog).toBeHidden();
});

test('drafts and unknown pages look the same to strangers', async ({ page }) => {
	for (const path of [
		`/projects/${DRAFT_SLUG}`,
		pages['not-found'],
		'/projects/Not_A_Slug',
		'/legal/other'
	]) {
		expect((await page.goto(path))!.status()).toBe(404);
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('This page is not here');
	}
});

test('sign in, see an own draft, sign out', async ({ page }) => {
	await signIn(page, CREATOR, `/projects/${DRAFT_SLUG}`);
	await expect(page).toHaveURL(`/projects/${DRAFT_SLUG}`);
	await expect(page.getByText('This project is a draft')).toBeVisible();
	await page.getByRole('button', { name: 'Sign out' }).click();
	await expect(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
	expect((await page.goto(`/projects/${DRAFT_SLUG}`))!.status()).toBe(404);
});

test('two-factor stands between signing in and the account', async ({ page }) => {
	// The two sizes run at once, and each code works once per account.
	test.slow();
	await signIn(page, ADMIN, '/search?type=mod');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Enter your code');
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	const code = page.getByLabel('Six-digit code');
	await code.fill('12');
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(code).toHaveAccessibleDescription('The code has six digits.');
	await expect(async () => {
		await code.fill(totp());
		await page.getByRole('button', { name: 'Continue' }).click();
		await expect(page).toHaveURL('/search?type=mod', { timeout: 2000 });
	}).toPass({ intervals: [12_000], timeout: 80_000 });
	await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();
	// Once signed in, neither step is shown again, and `next` stays on this site.
	await page.goto('/signin?next=//example.com');
	await expect(page).toHaveURL('/');
});

test('keyboard only', async ({ page, viewport }) => {
	const focused = () => page.evaluate(() => document.activeElement?.textContent?.trim());
	await open(page, '/');
	await page.keyboard.press('Tab');
	expect(await focused()).toBe('Skip to content');
	await expect(page.getByRole('link', { name: 'Skip to content' })).toBeInViewport();
	await page.keyboard.press('Enter');
	await page.keyboard.press('Tab');
	await expect(page.getByRole('main').getByLabel('Search projects')).toBeFocused();
	await page.keyboard.type('deep dread');
	await page.keyboard.press('Enter');
	await page.waitForURL('**/search?q=deep+dread');

	const link = page.locator(`main a[href^="${project}"]`);
	for (let i = 0; i < 60 && !(await link.evaluate((a) => a === document.activeElement)); i++)
		await page.keyboard.press('Tab');
	await expect(link).toBeFocused();
	expect(await link.evaluate((a) => getComputedStyle(a, '::after').outlineStyle)).toBe('solid');
	await page.keyboard.press('Enter');
	await page.waitForURL(`**${project}`);

	if (viewport!.width < 960) {
		await page.getByRole('button', { name: 'Menu' }).focus();
		await page.keyboard.press('Enter');
		const menu = page.getByRole('navigation', { name: 'Main' });
		await expect(menu).toBeVisible();
		await page.keyboard.press('Tab');
		expect(await focused()).toBe('ModKitsu');
		await page.keyboard.press('Escape');
		await expect(menu).toBeHidden();
		await expect(page.getByRole('button', { name: 'Menu' })).toBeFocused();
	}
});

test('nothing moves when the visitor asks for that', async ({ page, viewport }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await open(page, `${project}/gallery`);
	const moving = () => page.evaluate(() => document.getAnimations().length);
	if (viewport!.width < 960) {
		await page.getByRole('button', { name: 'Menu' }).click();
		expect(await moving()).toBe(0);
		await page.keyboard.press('Escape');
	}
	await page.getByRole('link', { name: 'Image 1 of 3' }).click();
	await expect(page.getByRole('dialog')).toBeVisible();
	expect(await moving()).toBe(0);
});

for (const [name, path] of Object.entries(pages)) {
	for (const colorScheme of ['light', 'dark'] as const) {
		test(`${name}, ${colorScheme}: accessible and fits`, async ({ page }, info) => {
			await page.emulateMedia({ colorScheme });
			await open(page, path);
			await page.evaluate(() => document.fonts.ready);
			// Lazy images below the fold would be missing from the picture.
			for (const image of await page.locator('main img').all()) {
				await image.scrollIntoViewIfNeeded();
				await expect
					.poll(() => image.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0))
					.toBe(true);
			}
			await page.evaluate(() => scrollTo(0, 0));
			await page.screenshot({
				path: `test-results/shots/${name}-${info.project.name}-${colorScheme}.png`,
				fullPage: true
			});
			const { violations } = await new AxeBuilder({ page })
				.withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
				.analyze();
			expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(' | ')}`)).toEqual([]);
			expect(
				await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
			).toBeLessThanOrEqual(0);
		});
	}
}
