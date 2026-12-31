import AxeBuilder from '@axe-core/playwright';
import { expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { account, choose, combo, filter, inspect, inspectBoth, open, signIn, test, totp } from './helpers.ts';

const { SLUG = '', DRAFT_SLUG = '', SHA512 = '', ADMIN = '', CREATOR = '', TOTP_SECRET = '' } = process.env;
const project = `/projects/${SLUG}`;
const pages = {
	home: '/',
	about: '/about',
	creators: '/creators',
	charts: '/charts',
	'charts-all': '/charts?period=all&type=mod',
	help: '/help',
	developers: '/developers',
	person: `/users/${CREATOR}`,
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
	'signin-cancelled': '/signin?problem=cancelled',
	terms: '/legal/terms',
	privacy: '/legal/privacy',
	'content-rules': '/legal/content-rules',
	legal: '/legal',
	copyright: '/legal/copyright',
	security: '/legal/security',
	rewards: '/legal/rewards',
	'rewards-info': '/legal/rewards-info',
	news: '/news',
	'news-post': '/news/one-account',
	changelog: '/changelog'
};

test('search with filters, open the project, download the matching file', async ({ page }) => {
	await open(page, '/');
	await page.getByRole('main').getByLabel('Search projects').fill('deep dread');
	await page.getByRole('main').getByRole('button', { name: 'Search' }).click();
	await page.waitForURL('**/search?q=deep+dread');
	// Changing a filter is enough; focus stays on it.
	await filter(page, 'Fabric');
	await page.waitForURL(/loader=fabric/);
	await expect(page.getByRole('checkbox', { name: 'Fabric', exact: true })).toBeFocused();
	await filter(page, '1.21.4');
	await page.waitForURL(/game_version=1\.21\.4/);
	await expect(page.getByRole('checkbox', { name: '1.21.4', exact: true })).toBeChecked();
	await page.locator(`a[href^="${project}?"]`).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Deep Dread');
	// The dialog knows the choice from the search, and has the file ready.
	await page.getByRole('main').getByRole('link', { name: 'Download', exact: true }).click();
	const dialog = page.getByRole('dialog', { name: 'Download Deep Dread' });
	await expect(dialog.getByRole('combobox', { name: 'Loader' })).toHaveText('Fabric');
	const direct = page.waitForEvent('download');
	await dialog.getByRole('link', { name: 'Download 1.0.0' }).click();
	expect((await direct).suggestedFilename()).toBe('mod.jar');
	await expect(dialog.getByText('It is on its way.')).toBeVisible();

	await open(page, `${project}/download?game_version=1.21.4&loader=fabric`);
	await expect(combo(page, 'Minecraft version')).toHaveText('1.21.4');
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

test('the download dialog asks only what has several answers', async ({ page }, info) => {
	const dialog = page.getByRole('dialog');
	await open(page, project);
	await page.getByRole('complementary').getByRole('link', { name: '1.20.1' }).click();
	// Of this Minecraft version there is one loader.
	await expect(dialog.getByRole('combobox', { name: 'Minecraft version' })).toHaveText('1.20.1');
	await expect(dialog.getByRole('combobox', { name: 'Loader' })).toHaveCount(0);
	await expect(dialog.getByRole('heading', { name: '0.9.0' })).toBeVisible();
	await choose(page, 'Minecraft version', '1.21.1');
	await expect(dialog.getByText('Choose what you play with')).toBeVisible();
	await choose(page, 'Loader', 'Quilt');
	await expect(dialog.getByRole('heading', { name: '1.0.0' })).toBeVisible();
	await expect(dialog.getByRole('link', { name: 'Cavern Lib' })).toBeVisible();
	await inspectBoth(page, info, `download-dialog-${info.project.name}`);
	await page.keyboard.press('Escape');
	await expect(dialog).toHaveCount(0);

	// One version for one Minecraft version and loader: nothing to choose.
	await page.goto(`/projects/${process.env.SLUG!.replace('deep-dread', 'kite-season')}`);
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByRole('main').getByRole('link', { name: 'Download', exact: true }).click();
	await expect(dialog.getByRole('combobox')).toHaveCount(0);
	await expect(dialog.getByRole('link', { name: 'Download 1.0.0' })).toBeVisible();
});

test('the ID of a project can be copied', async ({ page, context }) => {
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	await open(page, project);
	const { id } = await (await page.request.get(`/v1${project}`)).json();
	await page.getByRole('main').getByRole('button', { name: 'More' }).click();
	await page.getByRole('button', { name: 'Copy ID', exact: true }).click();
	expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(id);
});

test('back leads to where the visitor was, with its filters', async ({ page }) => {
	const back = page.getByRole('main').getByRole('link', { name: 'Back', exact: true });
	// Straight here: to the projects of this type.
	await open(page, project);
	await expect(back).toHaveAttribute('href', '/search?type=mod');

	await open(page, '/search?type=mod&q=deep+dread&loader=fabric');
	const from = new URL(page.url());
	await page.locator(`a[href^="${project}?"]`).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Deep Dread');
	// The other parts of the project do not count as a place to go back to.
	await page.getByRole('main').getByRole('link', { name: 'Versions', exact: true }).click();
	await page.waitForURL(/\/versions/);
	await back.click();
	await page.waitForURL(`**${from.pathname}${from.search}`);
});

test('another loader offers another file, or says there is none', async ({ page }) => {
	await open(page, `${project}/download`);
	await choose(page, 'Loader', 'Forge');
	await expect(page.getByRole('heading', { name: '0.9.0' })).toBeVisible();
	await page.goto(pages['download-none']);
	await expect(
		page.getByRole('heading', { name: 'No version for paper and Minecraft 1.8.9', exact: false })
	).toBeVisible();
});

test('the filters fit the type, count their results and can leave things out', async ({ page }, info) => {
	const group = (name: string) => page.getByRole('group', { name, exact: true });
	const show = async () => {
		const toggle = page.getByRole('button', { name: /^Filters/ });
		if ((await toggle.isVisible()) && (await toggle.getAttribute('aria-expanded')) !== 'true')
			await toggle.click();
	};
	await open(page, '/search?type=resourcepack');
	await show();
	await expect(group('Resolution')).toBeVisible();
	await expect(group('Runs on')).toHaveCount(0);
	await inspectBoth(page, info, `filters-resourcepack-${info.project.name}`);
	await open(page, '/search?type=plugin');
	await show();
	await expect(group('Platform')).toBeVisible();
	await expect(group('Resolution')).toHaveCount(0);
	await open(page, '/search?type=shader');
	await show();
	await expect(group('Performance impact')).toBeVisible();
	await expect(group('Loader').getByRole('checkbox', { name: 'Iris', exact: true })).toBeVisible();

	// Without words there is no ranking, so the numbers are those of the list.
	const library = SLUG.replace('deep-dread', 'cavern-lib');
	await open(page, `/search?type=mod&sort=downloads&depends_on=${library}`);
	await expect(page.locator(`a[href^="${project}"]`)).toBeVisible();
	await show();
	await expect(
		group('Loader').getByRole('checkbox', { name: 'Fabric', exact: true })
	).toHaveAccessibleDescription(/^1\b/);
	await group('Loader').getByRole('checkbox', { name: 'Leave out Fabric', exact: true }).click();
	await page.waitForURL(/not_loader=fabric/);
	await expect(page.locator(`a[href^="${project}"]`)).toHaveCount(0);
	await show();
	// Wanting it takes back leaving it out.
	await group('Loader').getByRole('checkbox', { name: 'Fabric', exact: true }).click();
	await page.waitForURL((url) => url.search.includes('loader=fabric') && !url.search.includes('not_loader'));
	await expect(page.locator(`a[href^="${project}"]`)).toBeVisible();
	await show();
	await group('Loader').getByRole('link', { name: 'Clear Loader' }).click();
	await page.waitForURL((url) => !url.search.includes('loader'));

	// A name nobody has is said.
	await open(page, '/search?depends_on=nobody-has-this');
	await expect(page.getByText('There is no project called “nobody-has-this”.').last()).toBeVisible();
});

test('the page of a version says what changed and how to build with it', async ({ page, context }, info) => {
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	await open(page, `${project}/versions`);
	await page.getByRole('link', { name: '1.0.0', exact: true }).click();
	await expect(page.getByRole('heading', { name: '1.0.0' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Changes' })).toBeVisible();
	await expect(combo(page, 'Minecraft version')).toHaveCount(0);
	await page.getByText('Developer information').click();
	const id = new URL(page.url()).searchParams.get('version')!;
	await expect(page.locator('pre')).toContainText(`modkitsu:${SLUG}:${id}`);
	await page.getByRole('button', { name: 'Copy Version ID' }).click();
	expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(id);
	await inspectBoth(page, info, `version-${info.project.name}`);
	await page.getByRole('link', { name: 'All versions' }).click();
	await page.waitForURL(`**${project}/versions`);
});

test('a filter can be taken off, and a project says what it runs on', async ({ page }) => {
	await open(page, '/search?q=deep+dread&loader=fabric');
	await page.getByRole('link', { name: 'Remove Fabric' }).click();
	await page.waitForURL('/search?q=deep+dread');
	await expect(page.getByRole('link', { name: 'Remove Fabric' })).toHaveCount(0);
	await open(page, project);
	const about = page.getByRole('complementary', { name: 'About this project' });
	await expect(about).toContainText('Client and server');
	await about.getByRole('link', { name: 'Forge', exact: true }).click();
	await expect(page.getByRole('heading', { name: '0.9.0' })).toBeVisible();
});

test('a wrong version is announced', async ({ page }) => {
	await open(page, '/search?game_version=!');
	await expect(page.getByRole('main').getByRole('status')).toHaveText(/not a game version/);
});

test('a long list of filters shows its first entries, and the rest in a box that scrolls', async ({
	page
}) => {
	await open(page, '/search');
	const toggle = page.getByRole('button', { name: /^Filters/ });
	if (await toggle.isVisible()) await toggle.click();
	const versions = page.getByRole('group', { name: 'Minecraft version' });
	const boxes = versions.getByRole('checkbox');
	const few = await boxes.count();
	expect(few).toBeLessThan(12);
	await versions.getByRole('button', { name: 'More of Minecraft version' }).click();
	expect(await boxes.count()).toBeGreaterThan(40);
	const box = versions.locator('.few');
	await expect.poll(() => box.evaluate((b) => b.style.height)).toBe('');
	const [seen, all] = await box.evaluate((b) => [b.clientHeight, b.scrollHeight]);
	expect(seen).toBeLessThan(230);
	expect(all).toBeGreaterThan(seen!);
	// What is chosen stays in sight when the box closes.
	const last = (await boxes.last().getAttribute('aria-label'))!;
	await filter(page, last);
	await page.waitForURL((url) => url.searchParams.has('game_version', last));
	await versions.getByRole('button', { name: 'Less of Minecraft version' }).click();
	await expect(boxes).toHaveCount(few + 1);
	await expect(page.getByRole('checkbox', { name: last, exact: true })).toBeChecked();
});

test('any number of versions and loaders at once', async ({ page }) => {
	await open(page, '/search');
	const total = async () => parseInt(await page.getByRole('main').getByRole('status').innerText());
	const chip = (name: string) => page.getByRole('link', { name: `Remove ${name}`, exact: true });
	await filter(page, '1.21.4');
	await expect(chip('1.21.4')).toBeVisible();
	const one = await total();
	await filter(page, '1.20.1');
	await expect(chip('1.20.1')).toBeVisible();
	await expect(chip('1.21.4')).toBeVisible();
	expect(new URL(page.url()).searchParams.getAll('game_version').sort()).toEqual(['1.20.1', '1.21.4']);
	expect(await total()).toBeGreaterThanOrEqual(one);
	await filter(page, 'Fabric');
	await filter(page, 'Forge');
	await expect(chip('Forge')).toBeVisible();
	await expect(chip('Fabric')).toBeVisible();
	await expect(page.getByRole('checkbox', { checked: true })).toHaveCount(4);
	await chip('1.21.4').click();
	await expect(chip('1.21.4')).toHaveCount(0);
	await expect(page.getByRole('checkbox', { checked: true })).toHaveCount(3);
});

test('the filters stand to the right of the results', async ({ page, viewport }) => {
	test.skip(viewport!.width < 1200, 'above the results on a small screen');
	await open(page, '/search');
	const filters = (await page.getByRole('group', { name: 'Loader' }).boundingBox())!;
	const result = (await page.locator('main li[data-id]').nth(1).boundingBox())!;
	expect(filters.x).toBeGreaterThan(result.x + result.width);
});

test('results go on while scrolling', async ({ page }) => {
	await open(page, '/search?sort=updated');
	const rows = page.locator('main li[data-id]');
	await page.getByRole('contentinfo').scrollIntoViewIfNeeded();
	await expect.poll(() => rows.count()).toBeGreaterThan(20);
	const ids = await rows.evaluateAll((all) => all.map((row) => (row as HTMLElement).dataset.id));
	expect(new Set(ids).size).toBe(ids.length);
	// Back from a project, what was loaded is still there, also when that is at once.
	await rows.nth(20).getByRole('link').first().click();
	await page.waitForURL(/\/projects\//);
	await page.goBack();
	await expect.poll(() => rows.count()).toBeGreaterThan(20);
});

test('more results that do not come can be asked for again', async ({ page }) => {
	await page.route('**/search/more?*', (route) => route.fulfill({ status: 503, body: '{}' }));
	await open(page, '/search?sort=updated');
	await page.getByRole('contentinfo').scrollIntoViewIfNeeded();
	await expect(page.getByText('More projects could not be loaded.')).toBeVisible();
	await page.unroute('**/search/more?*');
	await page.getByRole('link', { name: 'Try again' }).click();
	await expect.poll(() => page.locator('main li[data-id]').count()).toBeGreaterThan(20);
	await expect(page.getByText('More projects could not be loaded.')).toHaveCount(0);
});

test.describe('without JavaScript', () => {
	test.use({ javaScriptEnabled: false });
	test('search, read and download', async ({ page, viewport }) => {
		await page.goto('/');
		if (viewport!.width < 768) await page.getByRole('button', { name: 'Menu' }).click();
		await page
			.getByRole('navigation', { name: 'Main' })
			.getByRole('link', { name: 'Mods', exact: true })
			.click();
		await page.getByRole('link', { name: 'Load more' }).click();
		await expect(page).toHaveURL(/cursor=/);
		await expect(page.locator('main li[data-id]').first()).toBeVisible();
		await page.goBack();
		await page.getByRole('checkbox', { name: 'Fabric', exact: true }).check();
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

test('what authors write cannot run anything, and images come from our own server', async ({ page }) => {
	const asked = new Set<string>();
	page.on('request', (r) => asked.add(new URL(r.url()).hostname));
	const response = await open(page, project);
	const policy = response!.headers()['content-security-policy'];
	expect(policy).toMatch(/script-src 'self' https:\/\/www\.googletagmanager\.com 'nonce-[^']+';/);
	expect(policy).not.toMatch(/unsafe-(inline|eval)/);
	expect(await page.evaluate(() => 'pwned' in window)).toBe(false);
	await expect(page.locator('.prose script')).toHaveCount(0);
	await expect(page.locator('.prose').getByRole('link', { name: 'Source code' })).toHaveAttribute(
		'rel',
		/nofollow/
	);
	// A folded part opens with its name.
	await expect(page.getByText('echoes = true')).toBeHidden();
	await page.locator('.prose summary').click();
	await expect(page.getByText('echoes = true')).toBeVisible();
	const image = page.locator('.prose').getByRole('img', { name: 'Screenshot' });
	await image.scrollIntoViewIfNeeded();
	await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1500);
	// Nobody else learns who reads this page.
	expect([...asked].filter((host) => !host.endsWith(new URL(page.url()).hostname))).toEqual([]);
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
		'/legal/other',
		'/legal/toString',
		'/news/other'
	]) {
		expect((await page.goto(path))!.status()).toBe(404);
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('This page is not here');
	}
});

test('sign in, see an own draft, sign out', async ({ page }) => {
	await signIn(page, CREATOR, `/projects/${DRAFT_SLUG}`);
	await expect(page).toHaveURL(`/projects/${DRAFT_SLUG}`);
	await expect(page.getByText('This project is a draft')).toBeVisible();
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await (await account(page)).getByRole('button', { name: 'Sign out' }).click();
	await expect(page.getByRole('banner').getByRole('link', { name: 'Sign in' })).toBeVisible();
	expect((await page.goto(`/projects/${DRAFT_SLUG}`))!.status()).toBe(404);
});

test('cancelling at the provider leads back to a page', async ({ page }) => {
	await page.goto(`/signin?next=${encodeURIComponent(project)}`);
	await page.getByRole('link', { name: 'Continue with GitHub' }).click();
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.getByText('You cancelled signing in')).toBeVisible();
	// The second try still leads where the first one would have.
	await page.getByRole('link', { name: 'Continue with GitHub' }).click();
	await page.getByLabel('Sign in as').fill(CREATOR);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page).toHaveURL(project);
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
		await code.fill(totp(TOTP_SECRET));
		await page.getByRole('button', { name: 'Continue' }).click();
		await expect(page).toHaveURL('/search?type=mod', { timeout: 2000 });
	}).toPass({ intervals: [12_000], timeout: 80_000 });
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await expect((await account(page)).getByRole('button', { name: 'Sign out' })).toBeVisible();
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
	// The home page lists projects too.
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Explore');

	// The filters are many; a shortcut leads past them.
	const skip = page.getByRole('link', { name: 'Skip to results' });
	if (viewport!.width >= 768) {
		for (let i = 0; i < 20 && !(await skip.evaluate((a) => a === document.activeElement)); i++)
			await page.keyboard.press('Tab');
		await expect(skip).toBeInViewport();
		await page.keyboard.press('Enter');
	}
	const link = page.locator(`main a[href^="${project}"]`);
	for (let i = 0; i < 60 && !(await link.evaluate((a) => a === document.activeElement)); i++)
		await page.keyboard.press('Tab');
	await expect(link).toBeFocused();
	expect(await link.evaluate((a) => getComputedStyle(a, '::after').outlineStyle)).toBe('solid');
	await page.keyboard.press('Enter');
	await page.waitForURL(`**${project}`);

	if (viewport!.width < 768) {
		await page.getByRole('button', { name: 'Menu' }).focus();
		await page.keyboard.press('Enter');
		const menu = page.getByRole('navigation', { name: 'Main' });
		await expect(menu).toBeVisible();
		await page.keyboard.press('Tab');
		expect(await focused()).toBe('Home');
		await page.keyboard.press('Escape');
		await expect(menu).toBeHidden();
		await expect(page.getByRole('button', { name: 'Menu' })).toBeFocused();
	}
});

test('nothing moves when the visitor asks for that', async ({ page, viewport }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await open(page, `${project}/gallery`);
	const moving = () => page.evaluate(() => document.getAnimations().length);
	if (viewport!.width < 768) {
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
			await inspect(page, info, `${name}-${info.project.name}-${colorScheme}`);
		});
	}
}

test('search engines and shared links are told what a page is', async ({ page, request }) => {
	const says = (name: string) => page.locator(`head > meta[property="${name}"], head > meta[name="${name}"]`);
	await open(page, `${project}?loader=fabric`);
	const { origin } = new URL(page.url());
	await expect(page.locator('head > link[rel=canonical]')).toHaveAttribute('href', origin + project);
	await expect(says('og:title')).toHaveAttribute('content', 'Deep Dread: Minecraft mod');
	await expect(says('robots')).toHaveCount(0);
	const facts = JSON.parse((await page.locator('script[type="application/ld+json"]').textContent())!);
	expect(facts).toMatchObject({ '@type': 'SoftwareApplication', name: 'Deep Dread', url: origin + project });

	// Somebody's own pages, forms and mixes of filters are not for finding.
	for (const path of ['/signin', '/search?q=deep', `${project}/report`, '/legal/terms']) {
		await open(page, path);
		await expect(says('robots')).toHaveAttribute('content', 'noindex');
	}
	const map = await (await request.get('/sitemap.xml')).text();
	expect(map).toContain(`<loc>${origin}${project}</loc>`);
	expect(map).not.toContain(DRAFT_SLUG);
	expect(await (await request.get('/robots.txt')).text()).toContain(`Sitemap: ${origin}/sitemap.xml`);
	for (const path of [
		'/og.png',
		'/favicon.ico',
		'/icon-512.png',
		'/apple-touch-icon.png',
		'/manifest.webmanifest'
	])
		expect((await request.get(path)).status(), path).toBe(200);
});
