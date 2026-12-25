import { expect, type Browser, type Page } from '@playwright/test';
import { createHash, randomUUID } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { eicar, jar, png } from './files.ts';
import { inspectBoth, open, signIn, test, totp } from './helpers.ts';

const { SLUG = '', ADMIN_SESSION = '', ADMIN_CSRF = '' } = process.env;
const unique = () => randomUUID().slice(0, 8);
const main = (page: Page) => page.getByRole('main');

/** A person of their own window; the names are new, so that runs do not meet. */
async function person(browser: Browser, name: string, next = '/') {
	const page = await (await browser.newContext()).newPage();
	await signIn(page, name, next);
	return page;
}

/** Gives a signed-in person a role, as the seeded administrator would. */
async function promote(page: Page, name: string, role: string) {
	const headers = { cookie: `__Host-session=${ADMIN_SESSION}`, 'x-csrf-token': ADMIN_CSRF };
	const { id } = await (await page.request.fetch(`/v1/users/${name}`, { headers })).json();
	const answer = await page.request.fetch(`/v1/users/${id}/role`, { method: 'PUT', headers, data: { role } });
	expect(answer.status()).toBe(200);
}

/** Turns on two-factor on the open settings page and returns the key. */
async function enrol(page: Page) {
	await page.getByRole('button', { name: 'Set up two-factor' }).click();
	const secret = (await main(page).locator('code').textContent())!.replaceAll(' ', '');
	await page.getByLabel('Six-digit code').fill(totp(secret));
	await page.getByRole('button', { name: 'Turn on' }).click();
	await expect(page.getByRole('heading', { name: 'Turn it off' })).toBeVisible();
	return secret;
}

async function moderator(browser: Browser, name: string) {
	const page = await person(browser, name);
	await promote(page, name, 'moderator');
	await page.goto('/moderation');
	await expect(page).toHaveURL('/settings/security');
	await enrol(page);
	return page;
}

async function createProject(page: Page, slug: string, title: string) {
	await open(page, '/dashboard/new');
	await page.getByLabel('Address').fill(slug);
	await page.getByLabel('Title').fill(title);
	await page.getByLabel('Summary').fill('Made by a test');
	await page.getByLabel('License').fill('MIT');
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText(title);
}

/** Adds a version with one file and submits it. */
async function submitVersion(page: Page, slug: string, number: string, file: Buffer) {
	await open(page, `/dashboard/${slug}/versions/new`);
	await page.getByLabel('Version number').fill(number);
	await page.getByRole('checkbox', { name: 'Fabric' }).check();
	await page.getByRole('checkbox', { name: '1.21.4' }).check();
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByRole('heading', { name: `Version ${number}` })).toBeVisible();
	await page.getByLabel('File', { exact: true }).setInputFiles({
		name: 'test.jar',
		mimeType: 'application/java-archive',
		buffer: file
	});
	await page.getByRole('button', { name: 'Upload file' }).click();
	await expect(page.getByText('test.jar').first()).toBeVisible();
	await page.getByRole('button', { name: 'Submit for review' }).click();
}

const clean = () =>
	jar({ 'fabric.mod.json': '{"schemaVersion":1,"id":"e2e","version":"1"}', nonce: unique() });

test('from a new project to a download, a rejection, an appeal and a report', async ({
	browser,
	page
}, info) => {
	test.setTimeout(420_000);
	const id = unique();
	const [slug, title] = [`flow-${id}`, `Flow ${id}`];
	const shot = (on: Page, name: string) => inspectBoth(on, info, `${name}-${info.project.name}`);

	// The creator starts with nothing.
	await signIn(page, `maker${id}`, '/dashboard');
	await expect(page.getByRole('heading', { name: 'You have no projects yet' })).toBeVisible();
	await shot(page, 'dashboard-empty');
	await main(page).getByRole('link', { name: 'New project' }).click();
	await page.getByLabel('Address').fill(SLUG);
	await page.getByLabel('Title').fill(title);
	await page.getByLabel('Summary').fill('Made by a test');
	await page.getByLabel('License').fill('MIT');
	await page.getByLabel('Description').fill('## Hello\n\nSome *text*.');
	await page.getByRole('button', { name: 'Create project' }).click();
	// A taken address is said at the field, which gets the focus; the rest stays.
	await expect(page.getByLabel('Address')).toHaveAttribute('aria-invalid', 'true');
	await expect(page.getByLabel('Address')).toBeFocused();
	await expect(page.getByLabel('Title')).toHaveValue(title);
	await shot(page, 'project-new-error');
	await page.getByLabel('Address').fill(slug);
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page).toHaveURL(`/dashboard/${slug}`);
	await shot(page, 'project-empty');

	// Pictures.
	await main(page).getByRole('link', { name: 'Images' }).click();
	const image = (rgb: [number, number, number]) => ({
		name: 'a.png',
		mimeType: 'image/png',
		buffer: png(640, 360, rgb)
	});
	await page.getByLabel('New icon').setInputFiles(image([40, 120, 90]));
	await page.getByRole('button', { name: 'Upload new icon' }).click();
	await expect(page.getByRole('button', { name: 'Remove icon' })).toBeVisible({ timeout: 20_000 });
	await page.getByLabel('Add to the gallery').setInputFiles(image([150, 60, 40]));
	await page.getByRole('button', { name: 'Upload add to the gallery' }).click();
	await expect(page.getByRole('img', { name: 'Gallery image 1' })).toBeVisible({ timeout: 20_000 });
	await shot(page, 'project-images');
	await page.getByRole('button', { name: 'Remove gallery image 1' }).click();
	await expect(page.getByText('No images yet')).toBeVisible();

	// A version that depends on another project, with the file sent straight to storage.
	await open(page, `/dashboard/${slug}/versions/new`);
	await page.getByLabel('Version number').fill('1.0.0');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('Choose or write at least one valid version.')).toBeVisible();
	await page.getByRole('checkbox', { name: '1.21.4' }).check();
	await page.getByLabel('Other Minecraft versions').fill('1.21.3');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('Choose at least one.')).toBeVisible();
	await page.getByRole('checkbox', { name: 'Fabric' }).check();
	await page.getByRole('textbox', { name: 'Project 1' }).fill('no-such-project-here');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('There is no project "no-such-project-here".')).toBeVisible();
	await page.getByRole('textbox', { name: 'Project 1' }).fill(`http://localhost:8080/projects/${SLUG}`);
	await page.getByRole('button', { name: 'Add another project' }).click();
	await expect(page.getByRole('textbox', { name: 'Project 2' })).toBeVisible();
	await expect(page.getByRole('textbox', { name: 'Project 1' })).toHaveValue(/projects/);
	await shot(page, 'version-new');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByRole('heading', { name: 'Version 1.0.0' })).toBeVisible();
	await shot(page, 'version-draft');

	const file = clean();
	const sha512 = createHash('sha512').update(file).digest('hex');
	await page.getByLabel('File', { exact: true }).setInputFiles({
		name: 'flow.jar',
		mimeType: 'application/java-archive',
		buffer: file
	});
	await page.getByRole('button', { name: 'Upload file' }).click();
	await expect(page.getByText(sha512)).toBeVisible({ timeout: 20_000 });
	await shot(page, 'version-uploaded');
	await page.getByRole('button', { name: 'Submit for review' }).click();
	// Nobody reloads this page: it follows the scan and the review by itself.
	await expect(main(page).getByText('In review', { exact: true })).toBeVisible({ timeout: 90_000 });
	await shot(page, 'version-review');
	// A moment of trouble does not end that.
	const trouble = {
		type: 'data',
		nodes: [{ type: 'skip' }, { type: 'error', error: { status: 429, message: 'x' } }]
	};
	await page.route(/__data\.json/, (route) => route.fulfill({ json: trouble }), { times: 1 });
	await expect(page.getByRole('heading', { name: 'Too many requests' })).toBeVisible({ timeout: 30_000 });
	await expect(main(page).getByText('In review', { exact: true })).toBeVisible({ timeout: 30_000 });

	// The moderator is sent to two-factor first, then approves.
	const first = await person(browser, `moda${id}`);
	await expect((await first.request.get('/moderation')).status()).toBe(404);
	await promote(first, `moda${id}`, 'moderator');
	await open(first, '/moderation');
	await expect(first).toHaveURL('/settings/security');
	await expect(first.getByText('Moderation needs two-factor authentication.')).toBeVisible();
	await shot(first, 'security-staff');
	await enrol(first);
	await first.goto('/moderation');
	await expect(first.getByRole('link', { name: title })).toBeVisible();
	await shot(first, 'moderation-queue');
	await first.getByRole('link', { name: title }).click();
	await expect(first.getByText(sha512)).toBeVisible();
	await shot(first, 'moderation-item');
	await first.getByLabel('Reason').fill('Looks fine');
	await first.getByRole('button', { name: 'Approve and publish' }).click();
	await expect(first).toHaveURL('/moderation');
	await expect(first.getByRole('link', { name: title })).toHaveCount(0);

	await expect(page.getByText('This version passed')).toBeVisible({ timeout: 30_000 });
	await page.getByRole('link', { name: 'Next: make the project public' }).click();
	await shot(page, 'project-ready');
	await page.getByRole('button', { name: 'Make the project public' }).click();
	await expect(main(page).getByText('Public', { exact: true })).toBeVisible();

	// Anybody can download it now, and gets the same bytes.
	const visitor = await (await browser.newContext()).newPage();
	await open(visitor, `/projects/${slug}/download`);
	const started = visitor.waitForEvent('download');
	await visitor.getByRole('link', { name: 'Download flow.jar' }).click();
	const got = await readFile(await (await started).path());
	expect(createHash('sha512').update(got).digest('hex')).toBe(sha512);

	// Malware is rejected without a person, and the page says why.
	await submitVersion(page, slug, '1.0.1', jar({ 'eicar.com': eicar, nonce: unique() }));
	await expect(main(page).getByText('Rejected', { exact: true }).first()).toBeVisible({ timeout: 90_000 });
	await expect(page.getByText('Automatic check: a file is malicious')).toBeVisible();
	await expect(page.getByText('Blocked: a threat was found')).toBeVisible();
	await shot(page, 'version-rejected');

	// A rejection by a person can be appealed; only another person may answer.
	await submitVersion(page, slug, '1.0.2', clean());
	await expect(main(page).getByText('In review', { exact: true })).toBeVisible({ timeout: 90_000 });
	await first.goto('/moderation');
	await first.getByRole('link', { name: title }).click();
	await first.getByLabel('Reason').fill('The name copies another mod');
	await first.getByRole('button', { name: 'Reject' }).click();
	await expect(first).toHaveURL('/moderation');
	await expect(page.getByText('The name copies another mod')).toBeVisible({ timeout: 30_000 });
	await page.getByText('Appeal this decision').click();
	await page.getByLabel('Why is the decision wrong?').fill('It is my own mod');
	await page.getByRole('button', { name: 'Send appeal' }).click();
	await expect(page.getByText('You appealed.')).toBeVisible();

	const appeal = (on: Page) => on.getByRole('listitem').filter({ hasText: title });
	await open(first, '/moderation/appeals');
	await shot(first, 'moderation-appeals');
	await appeal(first).getByLabel('Answer to the team').fill('No');
	await appeal(first).getByRole('button', { name: 'Accept' }).click();
	await expect(appeal(first).getByRole('alert')).not.toBeEmpty();
	const second = await moderator(browser, `modb${id}`);
	await open(second, '/moderation/appeals');
	await appeal(second).getByLabel('Answer to the team').fill('You are right');
	await appeal(second).getByRole('button', { name: 'Accept' }).click();
	await expect(appeal(second)).toHaveCount(0);
	await expect(page.getByText('This version passed')).toBeVisible({ timeout: 30_000 });
	await expect(page.getByText('Your appeal was accepted.')).toBeVisible();
	await shot(page, 'version-appealed');

	// Somebody reports the project, and a moderator hides it.
	const reporter = await person(browser, `reporter${id}`, `/projects/${slug}`);
	await reporter.getByRole('link', { name: 'Report' }).click();
	await expect(reporter.getByRole('heading', { name: 'Report this project' })).toBeVisible();
	await reporter.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await shot(reporter, 'report');
	await reporter.getByLabel('Version').selectOption('1.0.0');
	await reporter.getByLabel('What is wrong?').fill('It asks for my password');
	await reporter.getByRole('button', { name: 'Send report' }).click();
	await expect(reporter.getByText('Thank you, the report was sent.')).toBeVisible();
	await shot(reporter, 'report-sent');
	await open(second, '/moderation/reports');
	await shot(second, 'moderation-reports');
	await second.getByRole('link', { name: title }).click();
	await expect(second).toHaveURL(/\/moderation\/items\//);
	await expect(second.getByText('It asks for my password')).toBeVisible();
	await shot(second, 'moderation-report-item');
	await second.getByLabel('Reason').fill('It asks for passwords');
	await second.getByRole('button', { name: 'Hide the project' }).click();
	await expect(second).toHaveURL('/moderation');
	await expect
		.poll(async () => (await visitor.goto(`/projects/${slug}`))!.status(), { timeout: 30_000 })
		.toBe(404);
	await open(page, `/dashboard/${slug}`);
	await expect(page.getByText('It asks for passwords')).toBeVisible();
	await expect(page.getByText('Appeal this decision')).toBeVisible();
	await shot(page, 'project-hidden');
	await open(page, '/dashboard');
	await shot(page, 'dashboard');
});

test('team: roles and shares', async ({ browser, page }, info) => {
	const id = unique();
	const slug = `team-${id}`;
	const helper = await person(browser, `helper${id}`);
	await signIn(page, `lead${id}`);
	await createProject(page, slug, `Team ${id}`);
	await main(page).getByRole('link', { name: 'Team' }).click();
	const name = page.getByLabel('User name');
	await name.fill(`nobody${id}`);
	await page.getByRole('button', { name: 'Add to the team' }).click();
	await expect(name).toHaveAccessibleDescription('Nobody here has that user name.');
	await name.fill(`Helper${id}`);
	await page.getByRole('button', { name: 'Add to the team' }).click();
	const share = (who: string) => page.getByLabel(`Share of ${who}${id} in percent`);
	await expect(share('helper')).toHaveValue('0');

	await share('helper').fill('33.33');
	await expect(page.getByText('Total 133.33%, but it must be 100%')).toBeVisible();
	await page.getByRole('button', { name: 'Save team' }).click();
	await expect(page.getByText('The shares must add up to 100%.')).toBeVisible();
	await expect(share('helper')).toHaveValue('33.33');
	await inspectBoth(page, info, `team-${info.project.name}`);
	await share('lead').fill('66.67');
	await share('lead').press('Enter');
	await expect(page.getByText('Team saved')).toBeVisible();
	await page.reload();
	await expect(share('lead')).toHaveValue('66.67');

	// An uploader adds versions, but edits neither the page nor the team.
	await open(helper, `/dashboard/${slug}`);
	await expect(main(helper).getByRole('link', { name: 'New version' })).toBeVisible();
	await expect(main(helper).getByRole('link', { name: 'Team' })).toHaveCount(0);
	for (const path of ['team', 'details', 'images'])
		expect((await helper.goto(`/dashboard/${slug}/${path}`))!.status()).toBe(404);

	await page.getByRole('button', { name: `Remove helper${id}` }).click();
	await expect(share('helper')).toHaveCount(0);
	await expect(share('lead')).toHaveValue('100');
	expect((await helper.goto(`/dashboard/${slug}`))!.status()).toBe(404);
});

test('edit details and visibility', async ({ page }, info) => {
	const id = unique();
	await signIn(page, `editor${id}`);
	await createProject(page, `edit-${id}`, `Edit ${id}`);
	await main(page).getByRole('link', { name: 'Details' }).click();
	await page.getByLabel('Title').fill('A better name');
	await page.getByRole('button', { name: 'Save details' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('A better name');
	await page.getByRole('radio', { name: 'Public' }).check();
	await page.getByRole('button', { name: 'Save visibility' }).click();
	await expect(page.getByText('once one of its versions is published')).toBeVisible();
	await inspectBoth(page, info, `details-${info.project.name}`);
});

test('two-factor on and off', async ({ page }, info) => {
	await signIn(page, `safe${unique()}`, '/settings/security');
	await page.getByRole('button', { name: 'Set up two-factor' }).click();
	await expect(page.getByRole('img', { name: 'QR code' })).toBeVisible();
	const secret = (await main(page).locator('code').textContent())!.replaceAll(' ', '');
	const wrong = totp(secret, 0);
	await page.getByLabel('Six-digit code').fill(wrong);
	await page.getByRole('button', { name: 'Turn on' }).click();
	await expect(page.getByLabel('Six-digit code')).toHaveAccessibleDescription(/That code is wrong/);
	// The same key is still shown.
	await expect(main(page).locator('code')).toHaveText(secret.replace(/(.{4})(?=.)/g, '$1 '));
	await inspectBoth(page, info, `security-setup-${info.project.name}`);
	await page.getByLabel('Six-digit code').fill(totp(secret));
	await page.getByRole('button', { name: 'Turn on' }).click();
	await expect(page.getByRole('heading', { name: 'Turn it off' })).toBeVisible();
	await inspectBoth(page, info, `security-on-${info.project.name}`);
	// Each code works once; the next one is accepted a little early.
	await page.getByLabel('Six-digit code').fill(totp(secret, Date.now() + 30_000));
	await page.getByRole('button', { name: 'Turn off' }).click();
	await expect(page.getByRole('button', { name: 'Set up two-factor' })).toBeVisible();
});

test('API tokens are shown once', async ({ page, playwright }, info) => {
	await signIn(page, `robot${unique()}`, '/settings/tokens');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByLabel('Name').fill('build server');
	await page.getByRole('button', { name: 'Create token' }).click();
	await expect(page.getByText('Choose at least one.')).toBeVisible();
	await expect(page.getByLabel('Name')).toHaveValue('build server');
	await page.getByRole('checkbox', { name: 'Read your profile' }).check();
	await page.getByRole('button', { name: 'Create token' }).click();
	const token = (await page.getByRole('status').locator('code').textContent())!;
	await inspectBoth(page, info, `tokens-${info.project.name}`);
	const call = async () => {
		const client = await playwright.request.newContext({
			extraHTTPHeaders: { authorization: `Bearer ${token}` }
		});
		return (await client.get(new URL('/v1/me', page.url()).href)).status();
	};
	expect(await call()).toBe(200);
	await page.goto('/settings/tokens');
	expect(await page.content()).not.toContain(token);
	await page.getByRole('button', { name: 'Revoke build server' }).click();
	await expect(page.getByText('You have no tokens.')).toBeVisible();
	expect(await call()).toBe(401);
});

test('export the data, then delete the account', async ({ page }, info) => {
	const name = `leaver${unique()}`;
	await signIn(page, name, '/settings');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await inspectBoth(page, info, `settings-${info.project.name}`);
	const started = page.waitForEvent('download');
	await page.getByRole('link', { name: 'Download your data' }).click();
	expect(await readFile(await (await started).path(), 'utf8')).toContain(name);
	const confirm = page.getByLabel('Write your user name to confirm');
	await confirm.fill('somebody');
	await page.getByRole('button', { name: 'Delete account' }).click();
	await expect(confirm).toHaveAccessibleDescription(`Write ${name} to delete this account.`);
	await confirm.fill(name);
	await page.getByRole('button', { name: 'Delete account' }).click();
	await expect(page).toHaveURL('/');
	await expect(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
	expect((await page.context().cookies()).filter((c) => c.name === '__Host-session')).toEqual([]);
});

test('strangers are sent to sign in, and the menu fits the role', async ({ page, viewport }) => {
	for (const path of ['/dashboard', '/settings/tokens', '/moderation', `/projects/${SLUG}/report`]) {
		await page.goto(path);
		await expect(page).toHaveURL(`/signin?next=${encodeURIComponent(path)}`);
	}
	await signIn(page, `plain${unique()}`);
	if (viewport!.width < 960) await page.getByRole('button', { name: 'Menu' }).click();
	const menu = page.getByRole('navigation', { name: 'Main' });
	await expect(menu.getByRole('link', { name: 'Your projects' })).toBeVisible();
	await expect(menu.getByRole('link', { name: 'Settings' })).toBeVisible();
	await expect(menu.getByRole('link', { name: 'Moderation' })).toHaveCount(0);
	expect((await page.goto('/moderation'))!.status()).toBe(404);
});

test('with the keyboard: every control can be reached and seen, and a project created', async ({ page }) => {
	const id = unique();
	await signIn(page, `keys${id}`, '/dashboard/new');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByLabel('Type').focus();
	await page.keyboard.press('Tab');
	await page.keyboard.type(`keys-${id}`);
	await page.keyboard.press('Tab');
	await page.keyboard.type(`Keys ${id}`);
	await page.keyboard.press('Tab');
	await page.keyboard.type('Typed');
	await page.keyboard.press('Tab');
	await page.keyboard.type('MIT');
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(`/dashboard/keys-${id}`);

	const base = `/dashboard/keys-${id}`;
	for (const path of [
		...['/dashboard', base, `${base}/details`, `${base}/images`, `${base}/team`, `${base}/versions/new`],
		...['/settings', '/settings/security', '/settings/tokens', `/projects/${SLUG}/report`]
	]) {
		await open(page, path);
		// One stop per control; a group of radio buttons is one.
		const expected = await page.evaluate(() => {
			const all = [
				...document.querySelectorAll<HTMLElement>(
					'main :is(a[href], button, input, select, textarea, summary, [tabindex="0"])'
				)
			].filter((e) => e.checkVisibility() && !e.matches(':disabled, [type=hidden]'));
			return all.filter((e) => !e.matches('[type=radio]:not(:checked)')).length;
		});
		await page.locator('main').focus();
		let stops = 0;
		for (;;) {
			await page.keyboard.press('Tab');
			const on = await page.evaluate(() => {
				const e = document.activeElement!;
				const box = e.getBoundingClientRect();
				return {
					inside: !!e.closest('main'),
					seen: getComputedStyle(e).outlineStyle !== 'none' && box.bottom > 0 && box.top < innerHeight,
					what: e.outerHTML.slice(0, 120)
				};
			});
			if (!on.inside) break;
			expect(on.seen, `${path}: ${on.what}`).toBe(true);
			expect(++stops).toBeLessThan(200);
		}
		// The number field and the file picker of Chromium may count as more than one.
		expect(stops, path).toBeGreaterThanOrEqual(expected);
	}
});

test.describe('without JavaScript', () => {
	test.use({ javaScriptEnabled: false });
	test('forms work', async ({ page }) => {
		const id = unique();
		await signIn(page, `plain${id}`, '/dashboard/new');
		await page.getByLabel('Address').fill(SLUG);
		await page.getByLabel('Title').fill('No scripts');
		await page.getByLabel('Summary').fill('Made by a test');
		await page.getByLabel('License').fill('MIT');
		await page.getByRole('button', { name: 'Create project' }).click();
		await expect(page.getByLabel('Address')).toHaveAttribute('aria-invalid', 'true');
		await expect(page.getByLabel('Title')).toHaveValue('No scripts');
		await page.getByLabel('Address').fill(`plain-${id}`);
		await page.getByRole('button', { name: 'Create project' }).click();
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('No scripts');
		await page.goto(`/dashboard/plain-${id}/versions/new`);
		await page.getByLabel('Version number').fill('1.0');
		await page.getByRole('button', { name: 'Add another project' }).click();
		await expect(page.getByLabel('Version number')).toHaveValue('1.0');
		await expect(page.getByRole('textbox', { name: 'Project 2' })).toBeVisible();
		await page.getByRole('checkbox', { name: 'Fabric' }).check();
		await page.getByRole('checkbox', { name: '1.21.4' }).check();
		await page.getByRole('button', { name: 'Continue to the file' }).click();
		await expect(page.getByText('Uploading needs JavaScript')).toBeVisible();
	});
});
