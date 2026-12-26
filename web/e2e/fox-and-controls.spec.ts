import { expect } from '@playwright/test';
import { png } from './files.ts';
import { account, agree, combo, inspectBoth, main, menu, open, signIn, test, unique } from './helpers.ts';

const { ADMIN = '', ADMIN_SESSION = '' } = process.env;

test('the theme changes at a click and stays', async ({ page }) => {
	await page.emulateMedia({ colorScheme: 'light' });
	await open(page, '/charts');
	const paper = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor);
	const light = await paper();
	await page.getByRole('banner').getByRole('button', { name: 'Switch between light and dark' }).click();
	await expect.poll(paper).not.toBe(light);
	const dark = await paper();
	await page.reload();
	expect(await paper()).toBe(dark);
	// The server sends it that way, so nothing flashes.
	expect(await (await page.request.get('/help')).text()).toMatch(/<html[^>]*data-theme="dark"/);
});

test.describe('the fox', () => {
	test.use({ storageState: { cookies: [], origins: [] } });
	test('lives on the page, keeps out of the way and can be sent home', async ({ page }) => {
		await open(page, '/search');
		const fox = page.locator('.fox');
		const tail = fox.locator('[data-joint="tail"]').first();
		// It is alive: its tail moves while nobody does anything.
		await expect(tail).toHaveAttribute('transform', /./);
		const before = await tail.getAttribute('transform');
		await expect.poll(() => tail.getAttribute('transform')).not.toBe(before);
		// Only a picture for those who cannot see it.
		await expect(fox.getByRole('button')).toHaveCount(0);
		await page.goto('/signin');
		await expect(fox).toHaveCount(0);
		await open(page, '/search');
		await expect(fox).toBeVisible();
		const button = (await menu(page)).getByRole('button', { name: 'Fox' });
		await button.click();
		await expect(button).toHaveAttribute('aria-pressed', 'false');
		await expect(fox).toHaveCount(0);
		await page.reload();
		await page.waitForLoadState('networkidle');
		await expect(fox).toHaveCount(0);
	});
	test('sits still for those who asked for less motion', async ({ page }) => {
		await page.emulateMedia({ reducedMotion: 'reduce' });
		await open(page, '/search');
		await expect(page.locator('.fox')).toBeVisible();
		await page.waitForLoadState('networkidle');
		expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
	});
});

test('the sidebar folds, says so and stays that way', async ({ page, viewport }) => {
	test.skip(viewport!.width < 1024, 'the sidebar is a sheet on phones');
	await open(page, '/charts');
	const nav = await menu(page);
	const button = (name: string) => nav.getByRole('button', { name: `${name} sidebar` });
	const width = async () => Math.round((await nav.boundingBox())!.width);
	const wide = await width();
	await button('Collapse').click();
	await expect(button('Expand')).toBeVisible();
	await expect.poll(width).toBeLessThan(80);
	// The entries keep their names for those who cannot see the icons.
	await expect(nav.getByRole('link', { name: 'Explore' })).toBeVisible();
	await page.reload();
	expect(await width()).toBeLessThan(80);
	await open(page, '/charts');
	await button('Expand').click();
	await expect.poll(width).toBe(wide);
});

test('Ctrl+K finds pages and projects', async ({ page }) => {
	await open(page, '/charts');
	await page.keyboard.press('Control+k');
	const quick = page.getByRole('dialog', { name: 'Quick search' });
	const field = quick.getByRole('combobox');
	await expect(field).toBeFocused();
	await page.keyboard.press('Control+k');
	await expect(quick).toBeHidden();

	await page.getByRole('banner').getByRole('link', { name: 'Search projects and pages' }).click();
	await field.fill('deep dread');
	await expect(quick.getByRole('group', { name: 'Projects' }).getByRole('option').first()).toBeVisible();
	await page.keyboard.press('Enter');
	await page.waitForURL(/\/projects\//);
	await expect(quick).toBeHidden();

	await page.keyboard.press('Control+k');
	await field.fill('devel');
	await page.keyboard.press('Enter');
	await page.waitForURL('/developers');

	// The last entry asks the search page, also before the projects are in.
	await page.keyboard.press('Control+k');
	await field.fill('zzz nothing');
	await page.keyboard.press('Enter');
	await page.waitForURL('/search?q=zzz%20nothing');
});

test('a list of ours works from the keyboard', async ({ page }) => {
	await open(page, '/search');
	const loader = combo(page, 'Loader');
	await loader.focus();
	await page.keyboard.press('ArrowDown');
	await expect(loader).toHaveAttribute('aria-expanded', 'true');
	await page.keyboard.press('Escape');
	await expect(loader).toHaveAttribute('aria-expanded', 'false');
	await expect(loader).toBeFocused();
	await page.keyboard.type('neo');
	await page.keyboard.press('Enter');
	await page.waitForURL(/loader=neoforge/);
	await expect(loader).toHaveText('NeoForge');
	await expect(loader).toBeFocused();
});

test('a list unrolls from its button, and closes even while it does', async ({ page }) => {
	await open(page, '/search');
	const list = page.getByRole('listbox', { name: 'Loader' });
	const unrolling = () =>
		list.evaluate((el) =>
			el
				.getAnimations()
				.some((a) => (a.effect as KeyframeEffect).getKeyframes().some((frame) => 'clipPath' in frame))
		);
	await combo(page, 'Loader').click();
	await expect.poll(unrolling).toBe(true);
	await page.keyboard.press('Escape');
	await expect(list).toBeHidden();
	await combo(page, 'Loader').click();
	// At rest nothing is cut off, the shadow neither.
	await expect.poll(unrolling).toBe(false);
	await expect(list).toHaveCSS('clip-path', /^inset\(-48px round/);
	await page.getByRole('option', { name: 'Paper', exact: true }).click();
	await expect(list).toBeHidden();
	await page.waitForURL(/loader=paper/);
});

test('a field says itself what is missing', async ({ page }) => {
	await signIn(page, `blank${unique()}`, '/dashboard/new');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page.getByLabel('Address')).toBeFocused();
	await expect(page.locator('.pop:popover-open')).toBeVisible();
});

for (const [provider, named] of [
	['Google', false],
	['Microsoft', false],
	['Steam', true],
	['GitLab', true],
	['Discord', true]
] as const)
	test(`sign in with ${provider}`, async ({ page }) => {
		const name = `via${provider.toLowerCase()}${unique()}`;
		await expect(async () => {
			await page.goto('/signin?next=%2Fcharts');
			await page.getByRole('link', { name: `Continue with ${provider}` }).click();
			await page.getByLabel('Sign in as').fill(name, { timeout: 2000 });
		}).toPass({ intervals: [10_000], timeout: 90_000 });
		await page.getByRole('button', { name: 'Continue' }).click();
		if (!named) {
			// These give no public name, so the person chooses one and goes on to where they were.
			await expect(page.getByText('Welcome to ModKitsu.')).toBeVisible();
			await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
			await page.getByLabel('User name', { exact: true }).fill(name);
			await page.getByRole('button', { name: 'Save profile' }).click();
		}
		await expect(page).toHaveURL('/charts');
		await expect((await account(page)).getByText(name, { exact: true }).last()).toBeVisible();
	});

test('a picture of oneself', async ({ page }, info) => {
	const name = `face${unique()}`;
	await signIn(page, name, '/settings');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page
		.locator('input[type=file]')
		.setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: png(640, 360, [40, 120, 90]) });
	await expect(page.getByText('Picture saved')).toBeVisible();
	await open(page, `/users/${name}`);
	const face = main(page).getByRole('img').or(main(page).locator('img')).first();
	await expect.poll(() => face.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
	await inspectBoth(page, info, `profile-${info.project.name}`);
	await open(page, '/settings');
	await page.getByRole('button', { name: 'Remove picture' }).click();
	await agree(page, 'Remove');
	await expect(page.getByRole('button', { name: 'Remove picture' })).toHaveCount(0);
});

test('an administrator finds people', async ({ page, baseURL }, info) => {
	await page.context().addCookies([
		{
			name: '__Host-session',
			value: ADMIN_SESSION,
			domain: new URL(baseURL!).hostname,
			path: '/',
			secure: true
		}
	]);
	await open(page, '/admin/users');
	await page.getByPlaceholder('User name begins with').fill(ADMIN);
	await main(page).getByRole('button', { name: 'Search' }).click();
	await expect(main(page).getByText('Administrator (you)')).toBeVisible();
	await inspectBoth(page, info, `people-${info.project.name}`);
});
