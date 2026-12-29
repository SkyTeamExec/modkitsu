import { expect } from '@playwright/test';
import { png } from './files.ts';
import {
	account,
	agree,
	combo,
	inspectBoth,
	main,
	menu,
	open,
	person,
	signIn,
	test,
	unique
} from './helpers.ts';

const { ADMIN = '', ADMIN_SESSION = '', SLUG = '' } = process.env;
const SLUG_DOWNLOAD = `/projects/${SLUG}/download`;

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

test.describe('the mascot', () => {
	test.use({ storageState: { cookies: [], origins: [] } });
	test('lives on the page, keeps out of the way and can be sent home', async ({ page }) => {
		await open(page, '/search');
		const fox = page.locator('.fox');
		const strip = fox.locator('img');
		await expect.poll(() => strip.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
		// It is alive: another picture of it is shown while nobody does anything.
		const shown = () => strip.evaluate((img) => getComputedStyle(img).transform);
		const before = await shown();
		await expect.poll(shown).not.toBe(before);
		// Only a picture for those who cannot see it.
		await expect(fox.getByRole('button')).toHaveCount(0);
		await page.goto('/signin');
		await expect(fox).toHaveCount(0);
		await open(page, '/search');
		await expect(fox).toBeVisible();
		const button = (await menu(page)).getByRole('button', { name: 'Mascot' });
		await button.click();
		await expect(button).toHaveAttribute('aria-pressed', 'false');
		await expect(fox).toHaveCount(0);
		await page.reload();
		await page.waitForLoadState('networkidle');
		await expect(fox).toHaveCount(0);
	});
	test('turns round in depth and can be picked up', async ({ page }) => {
		await open(page, '/search');
		const fox = page.locator('.fox');
		const strip = fox.locator('img');
		const hand = fox.locator('.hand');
		await expect.poll(() => strip.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
		// It comes up from below the edge first.
		const height = page.viewportSize()!.height;
		await expect.poll(async () => (await hand.boundingBox())!.y).toBeLessThan(height - 30);
		// Under the cursor it stands still.
		await hand.hover({ force: true });
		await expect(strip).toHaveAttribute('data-clip', /idle|turn/);
		await expect(strip).toHaveAttribute('data-clip', 'idle');
		const at = (await hand.boundingBox())!;
		const [x, y] = [at.x + at.width / 2, at.y + at.height / 2];
		await page.mouse.move(x, y);
		await page.mouse.down();
		await page.mouse.move(x - 120, y - 300, { steps: 8 });
		await expect(strip).toHaveAttribute('data-clip', 'held');
		await expect.poll(async () => (await hand.boundingBox())!.y).toBeLessThan(at.y - 200);
		await page.mouse.up();
		// It falls back to the edge and goes on with its life.
		await expect.poll(async () => (await hand.boundingBox())!.y).toBeGreaterThan(at.y - 40);
		await expect(strip).not.toHaveAttribute('data-clip', 'held');
		// The picture for turning round is there before it is wanted.
		const fetched = () => performance.getEntriesByType('resource').map((entry) => entry.name);
		await expect.poll(async () => (await page.evaluate(fetched)).join()).toMatch(/\/turn\b[^/]*\.webp/);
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
	await expect(quick).toBeHidden();

	// The last entry asks the search page, also before the projects are in.
	await page.keyboard.press('Control+k');
	await field.fill('zzz nothing');
	await page.keyboard.press('Enter');
	await page.waitForURL('/search?q=zzz%20nothing');
});

test('a list of ours works from the keyboard', async ({ page }) => {
	await open(page, SLUG_DOWNLOAD);
	const loader = combo(page, 'Loader');
	await loader.focus();
	await page.keyboard.press('ArrowDown');
	await expect(loader).toHaveAttribute('aria-expanded', 'true');
	await page.keyboard.press('Escape');
	await expect(loader).toHaveAttribute('aria-expanded', 'false');
	await expect(loader).toBeFocused();
	await page.keyboard.type('for');
	await page.keyboard.press('Enter');
	await page.waitForURL(/loader=forge/);
	await expect(loader).toHaveText('Forge');
	await expect(loader).toBeFocused();
});

test('a list opens the same way every time, without a flash', async ({ page }) => {
	await open(page, SLUG_DOWNLOAD);
	// The download dialog, which is closed, has one of its own.
	const list = page
		.getByRole('listbox', { name: 'Loader', includeHidden: true })
		.and(page.locator(':not(dialog *)'));
	const loader = combo(page, 'Loader');
	/** What is seen of the list in every frame from the click until it rests. */
	const opening = async () => {
		await list.evaluate((el) => {
			const frames: number[] = [];
			Object.assign(window, { frames });
			const look = () => {
				const { display, opacity } = getComputedStyle(el);
				if (display !== 'none') frames.push(Number(opacity));
				if (frames.at(-1) !== 1) requestAnimationFrame(look);
			};
			requestAnimationFrame(look);
		});
		await loader.click();
		await expect(list).toHaveCSS('opacity', '1');
		await expect(list).toHaveCSS('transform', 'none');
		return page.evaluate(() => (window as unknown as { frames: number[] }).frames);
	};
	for (let time = 0; time < 3; time++) {
		const frames = await opening();
		// Were it painted before it is in place, it would be there, gone, and there again.
		expect(frames[0], `time ${time + 1}`).toBeLessThan(0.5);
		expect(frames).toEqual(frames.toSorted((a, b) => a - b));
		await page.keyboard.press('Escape');
		await expect(list).toBeHidden();
	}
	await loader.click();
	await page.getByRole('option', { name: 'Forge', exact: true }).click();
	await expect(list).toBeHidden();
	await page.waitForURL(/loader=forge/);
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
	['Modrinth', true],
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

test('an administrator finds people and changes a role', async ({ browser, page, baseURL }, info) => {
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
	await expect(main(page).getByText('This is you')).toBeVisible();
	await inspectBoth(page, info, `people-${info.project.name}`);

	// Somebody else gets another role, in a dialog that says what each one may do.
	const name = `role${unique()}`;
	await person(browser, name);
	await open(page, `/admin/users?q=${name}`);
	await main(page)
		.getByRole('link', { name: `Role of ${name}` })
		.click();
	const dialog = page.getByRole('dialog', { name: `Role of ${name}` });
	await expect(dialog.getByRole('radio', { name: /^User/ })).toBeChecked();
	await inspectBoth(page, info, `people-role-${info.project.name}`);
	await dialog.getByRole('radio', { name: /^Creator/ }).check();
	await dialog.getByRole('button', { name: 'Save role' }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(main(page).getByRole('row').filter({ hasText: name })).toContainText('Creator');

	await open(page, '/admin/revenue');
	await inspectBoth(page, info, `admin-revenue-${info.project.name}`);
	await main(page).getByRole('link', { name: 'Settle a month' }).click();
	await expect(page.getByRole('dialog', { name: 'Settle a month' })).toBeVisible();
	await inspectBoth(page, info, `admin-settle-${info.project.name}`);
});

test('a long list has pages', async ({ page }) => {
	await signIn(page, `many${unique()}`, '/settings/tokens');
	await page.waitForURL('/settings/tokens');
	const origin = new URL(page.url()).origin;
	for (let n = 1; n <= 21; n++) {
		const made = await page.request.post('/settings/tokens?/create', {
			headers: { origin },
			form: { name: `token ${n}`, scope: 'profile:read', days: '30' }
		});
		expect(made.ok()).toBe(true);
	}
	await open(page, '/settings/tokens');
	const rows = page.getByRole('list', { name: 'Your API tokens' }).getByRole('button', { name: /^Revoke/ });
	await expect(rows).toHaveCount(20);
	await page.getByRole('link', { name: 'Next page' }).click();
	await page.waitForURL(/tokens=2/);
	await expect(rows).toHaveCount(1);
	// The last one of a page takes the page along.
	await rows.click();
	await agree(page, 'Revoke');
	await expect(rows).toHaveCount(20);
	await expect(page.getByRole('navigation', { name: 'Pages of tokens' })).toHaveCount(0);
});

test('the page behind an open menu stays where it is on a phone', async ({ page }, info) => {
	test.skip(info.project.name !== 'mobile', 'A wide screen may scroll on: its menus are small.');
	await signIn(page, `still${unique()}`, `/projects/${SLUG}`);
	await page.waitForURL(`/projects/${SLUG}`);
	const at = () => page.evaluate(() => scrollY);
	/** Scrolls the page beside whatever is open, and says how far that went. */
	const scroll = async (by: number) => {
		const from = await at();
		await page.mouse.move(8, 90);
		await page.mouse.wheel(0, by);
		// Long enough for a page that does move.
		await page.waitForTimeout(400);
		return (await at()) - from;
	};
	const closes = async () => {
		await page.keyboard.press('Escape');
		expect(await scroll(60)).toBeGreaterThan(0);
		await scroll(-60);
	};

	await open(page, `/projects/${SLUG}`);
	await expect(await account(page)).toBeVisible();
	expect(await scroll(300)).toBe(0);
	await closes();

	await menu(page);
	expect(await scroll(300)).toBe(0);
	await closes();

	await main(page).getByRole('button', { name: 'More', exact: true }).click();
	await expect(page.locator('#more')).toBeVisible();
	expect(await scroll(300)).toBe(0);
	await closes();

	// A dialog, a list to choose from and a field that offers entries.
	await main(page).getByRole('link', { name: 'Save to a collection' }).click();
	await expect(page.getByRole('dialog')).toBeVisible();
	expect(await scroll(300)).toBe(0);
	await closes();

	await open(page, '/search');
	await page.getByRole('button', { name: /^Filters/ }).click();
	await combo(page, 'Sort by').click();
	await expect(page.getByRole('listbox')).toBeVisible();
	expect(await scroll(300)).toBe(0);
	await closes();

	// A tap beside it closes that one, also where the browser leaves the field its focus.
	const field = combo(page, 'Works with');
	await field.pressSequentially(SLUG.slice(0, 5));
	await expect(page.getByRole('listbox')).toBeVisible();
	expect(await scroll(300)).toBe(0);
	await page.locator('body').dispatchEvent('pointerdown');
	await expect(page.getByRole('listbox')).toHaveCount(0);
	expect(await scroll(60)).toBeGreaterThan(0);
});
