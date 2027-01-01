import { expect, type Page } from '@playwright/test';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { eicar, jar, png } from './files.ts';
import {
	account,
	agree,
	choose,
	clean,
	combo,
	createProject,
	decide,
	enrol,
	inspectBoth,
	main,
	menu,
	moderator,
	open,
	person,
	promote,
	reveal,
	review,
	signIn,
	submitVersion,
	suspicious,
	test,
	totp,
	unique
} from './helpers.ts';

const { SLUG = '' } = process.env;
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
	await combo(page, 'License').fill('MIT');
	await page.getByLabel('Description').fill('## Hello\n\nSome *text*.');
	await page.getByRole('button', { name: 'Create project' }).click();
	// A taken address is said at the field, which gets the focus; the rest stays.
	await expect(page.getByLabel('Address')).toHaveAttribute('aria-invalid', 'true');
	await expect(page.getByLabel('Address')).toBeFocused();
	await expect(page.getByLabel('Title')).toHaveValue(title);
	await shot(page, 'project-new-error');
	await page.getByLabel('Address').fill(slug);
	await page.getByRole('button', { name: 'Create project' }).click();
	// The details come first; the address they had before still leads there.
	await expect(page).toHaveURL(`/dashboard/${slug}`);
	await expect(main(page).getByRole('heading', { name: 'Details' })).toBeVisible();
	await page.goto(`/dashboard/${slug}/details`);
	await expect(page).toHaveURL(`/dashboard/${slug}`);
	await main(page).getByRole('link', { name: 'Versions', exact: true }).click();
	await expect(page).toHaveURL(`/dashboard/${slug}/versions`);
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
	// Nothing is removed before the answer.
	await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
	await expect(page.getByRole('img', { name: 'Gallery image 1' })).toBeVisible();
	await page.getByRole('button', { name: 'Remove gallery image 1' }).click();
	await agree(page, 'Remove');
	await expect(page.getByText('No images yet')).toBeVisible();

	// A version that depends on another project, with the file sent straight to storage.
	await open(page, `/dashboard/${slug}/versions/new`);
	await page.getByLabel('Version number').fill('1.0.0');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('Choose at least one version.')).toBeVisible();
	await (await reveal(page, '1.21.4')).check();
	// One from the box that opens.
	await (await reveal(page, '1.19.2')).check();
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('Choose at least one loader.')).toBeVisible();
	await (await reveal(page, 'Fabric')).check();
	const needed = combo(page, 'Project 1');
	await needed.fill('no-such-project-here');
	await needed.press('Tab');
	await page.getByRole('button', { name: 'Continue to the file' }).click();
	await expect(page.getByText('There is no project "no-such-project-here".')).toBeVisible();
	// By its name, chosen from what the search finds; then by its link.
	await needed.fill('Deep Dread');
	// Which one comes first is up to the search: earlier runs may have left others of this name.
	const found = page.getByRole('option', { name: /^Deep Dread \(/ }).first();
	const address = (await found.textContent())!.trim().slice('Deep Dread ('.length, -1);
	await found.click();
	await expect(needed).toHaveValue(address);
	await needed.fill(`http://localhost:8080/projects/${SLUG}`);
	await page.getByRole('button', { name: 'Add another project' }).click();
	await expect(combo(page, 'Project 2')).toBeVisible();
	await expect(needed).toHaveValue(/projects/);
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
	const failed = page.waitForResponse(/__data\.json/, { timeout: 30_000 });
	await page.route(/__data\.json/, (route) => route.fulfill({ json: trouble }), { times: 1 });
	await failed;
	await expect(page.getByRole('heading', { name: 'Too many requests' })).toHaveCount(0);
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
	await expect(first.getByRole('heading', { name: 'Test the version' })).toBeVisible();
	await shot(first, 'moderation-item');
	// The file to test is the one that was sent, which nobody else gets yet.
	const testing = first.waitForEvent('download');
	const testLink = first.getByRole('link', { name: 'Download to test' });
	await testLink.click();
	const tested = await readFile(await (await testing).path());
	expect(createHash('sha512').update(tested).digest('hex')).toBe(sha512);
	const testPath = (await testLink.getAttribute('href'))!;
	expect((await page.request.get(testPath, { maxRedirects: 0 })).status()).toBe(403);
	await first.getByText('Technical details').click();
	await expect(first.getByText(sha512)).toBeVisible();
	await decide(first, 'Approve');
	await expect(first.getByRole('link', { name: title })).toHaveCount(0);

	// The project is public with it, and the test did not count.
	await expect(page.getByText('This version passed')).toBeVisible({ timeout: 30_000 });
	await open(page, `/dashboard/${slug}`);
	await expect(main(page).locator('dl').getByText('Public', { exact: true })).toBeVisible();
	expect((await (await page.request.get(`/v1/projects/${slug}`)).json()).downloads).toBe(0);

	// Anybody can download it now, and gets the same bytes.
	const visitor = await (await browser.newContext()).newPage();
	await open(visitor, `/projects/${slug}/download`);
	const started = visitor.waitForEvent('download');
	await visitor.getByRole('link', { name: 'Download flow.jar' }).click();
	const got = await readFile(await (await started).path());
	expect(createHash('sha512').update(got).digest('hex')).toBe(sha512);

	// Each of the two projects leads to the other.
	await open(visitor, `/projects/${slug}`);
	await visitor.getByRole('complementary').getByRole('link', { name: 'Deep Dread' }).click();
	await visitor.waitForURL(new RegExp(`/projects/${SLUG}`));
	await visitor.getByRole('link', { name: 'Dependencies' }).click();
	await expect(main(visitor).getByRole('link', { name: title })).toBeVisible();

	// Malware is rejected without a person, and the page says why.
	await submitVersion(page, slug, '1.0.1', jar({ 'eicar.com': eicar, nonce: unique() }));
	await expect(main(page).getByText('Rejected', { exact: true }).first()).toBeVisible({ timeout: 90_000 });
	await expect(page.getByText('Automatic check: a file is malicious')).toBeVisible();
	await expect(page.getByText('Blocked: a threat was found')).toBeVisible();
	await shot(page, 'version-rejected');

	// A rejection by a person can be appealed; only another person may answer.
	await submitVersion(page, slug, '1.0.2', suspicious());
	await expect(main(page).getByText('In review', { exact: true })).toBeVisible({ timeout: 90_000 });
	await review(first, title, '/moderation/updates');
	await shot(first, 'moderation-update');
	await decide(first, 'Reject the version', 'The name copies another mod', '/moderation/updates');
	await expect(page.getByText('The name copies another mod')).toBeVisible({ timeout: 30_000 });
	await page.getByText('Appeal this decision').click();
	await page.getByLabel('Why is the decision wrong?').fill('It is my own mod');
	await page.getByRole('button', { name: 'Send appeal' }).click();
	await expect(page.getByText('You appealed.')).toBeVisible();

	const appeal = (on: Page) => on.getByRole('listitem').filter({ hasText: title });
	await open(first, '/moderation/appeals');
	await shot(first, 'moderation-appeals');
	// Closed when several wait.
	const unfold = (on: Page) =>
		appeal(on)
			.locator('details')
			.evaluate((d: HTMLDetailsElement) => (d.open = true));
	await unfold(first);
	await appeal(first)
		.getByRole('radio', { name: /^Accept/ })
		.check();
	await appeal(first).getByLabel('Message to the team').fill('No');
	await appeal(first)
		.getByRole('button', { name: /^Accept the appeal/ })
		.click();
	await expect(appeal(first).getByRole('alert')).not.toBeEmpty();
	const second = await moderator(browser, `modb${id}`);
	await open(second, '/moderation/appeals');
	await unfold(second);
	await appeal(second)
		.getByRole('radio', { name: /^Accept/ })
		.check();
	await appeal(second).getByLabel('Message to the team').fill('You are right');
	await appeal(second)
		.getByRole('button', { name: /^Accept the appeal/ })
		.click();
	await expect(appeal(second)).toHaveCount(0);
	await expect(page.getByText('This version passed')).toBeVisible({ timeout: 30_000 });
	await expect(page.getByText('Your appeal was accepted.')).toBeVisible();
	await shot(page, 'version-appealed');

	// Somebody reports the project, and a moderator hides it.
	const reporter = await person(browser, `reporter${id}`, `/projects/${slug}`);
	await main(reporter).getByRole('button', { name: 'More' }).click();
	await main(reporter).getByRole('link', { name: 'Report' }).click();
	await expect(reporter.getByRole('heading', { name: 'Report this project' })).toBeVisible();
	await reporter.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await shot(reporter, 'report');
	await choose(reporter, 'Version', '1.0.0');
	await reporter.getByLabel('What is wrong?').fill('It asks for my password');
	await reporter.getByRole('button', { name: 'Send report' }).click();
	await expect(reporter.getByText('Thank you, the report was sent.')).toBeVisible();
	await shot(reporter, 'report-sent');
	await open(second, '/moderation/reports');
	await shot(second, 'moderation-reports');
	await second.getByRole('link', { name: title }).click();
	await expect(second).toHaveURL(/\/moderation\/items\//);
	// The address changes before the page does, and the list shows the reports of earlier runs too.
	await expect(second.getByRole('heading', { name: 'Decide' })).toBeVisible();
	await expect(second.getByText('It asks for my password')).toBeVisible();
	await shot(second, 'moderation-report-item');
	await decide(second, 'Block the project', 'It asks for passwords', '/moderation/reports');
	await expect
		.poll(async () => (await visitor.goto(`/projects/${slug}`))!.status(), { timeout: 30_000 })
		.toBe(404);
	await open(page, `/dashboard/${slug}`);
	await expect(page.getByText('It asks for passwords')).toBeVisible();
	await expect(page.getByText('Appeal this decision')).toBeVisible();
	await shot(page, 'project-hidden');
	// It cannot be made undone by deleting it.
	await open(page, `/dashboard/${slug}`);
	await expect(page.getByText('so it cannot be deleted')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Delete project' })).toHaveCount(0);
	await open(page, '/dashboard');
	await shot(page, 'dashboard');
});

test('changes are asked for, then approved without a reload, then the project is deleted', async ({
	browser,
	page
}, info) => {
	test.setTimeout(240_000);
	const id = unique();
	const [slug, title] = [`again-${id}`, `Again ${id}`];
	await signIn(page, `again${id}`, '/dashboard');
	// The address of somebody's project at Modrinth stays free for them.
	await open(page, '/dashboard/new');
	await page.getByLabel('Address').fill('sodium');
	await page.getByLabel('Title').fill(title);
	await page.getByLabel('Summary').fill('Made by a test');
	await combo(page, 'License').fill('MIT');
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page.getByLabel('Address')).toHaveAttribute('aria-invalid', 'true');
	await expect(page.getByRole('link', { name: 'Copy your project from Modrinth' })).toBeVisible();
	await page.getByLabel('Address').fill(slug);
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page).toHaveURL(`/dashboard/${slug}`);

	await submitVersion(page, slug, '1.0.0', clean());
	const judge = await moderator(browser, `judge${id}`);
	await review(judge, title);
	await judge.getByRole('radio', { name: /^Ask for changes/ }).check();
	await judge.getByRole('button', { name: /^The description does not say/ }).click();
	await inspectBoth(judge, info, `moderation-return-${info.project.name}`);
	await judge.getByRole('button', { name: 'Ask for changes', exact: true }).click();
	await expect(judge).toHaveURL('/moderation');
	await open(page, `/dashboard/${slug}`);
	await expect(page.getByText('A moderator asks you to change something.')).toBeVisible();
	await expect(page.getByText('The description does not say what it does')).toBeVisible();
	await inspectBoth(page, info, `project-returned-${info.project.name}`);

	await main(page).getByRole('link', { name: 'submit the versions again' }).click();
	await expect(page.getByText('A moderator asks you to change something.')).toBeVisible();
	await main(page).getByRole('link', { name: '1.0.0' }).click();
	await page.getByRole('button', { name: 'Submit for review' }).click();
	await expect(main(page).getByText('In review', { exact: true })).toBeVisible({ timeout: 90_000 });
	// This page asks for nothing by itself: the news have to arrive.
	await open(page, `/dashboard/${slug}`);
	await expect(page.getByText('A moderator will review this project.')).toBeVisible();
	await review(judge, title);
	await decide(judge, 'Approve');
	await expect(main(page).locator('dl').getByText('Public', { exact: true })).toBeVisible({
		timeout: 30_000
	});

	await open(page, `/dashboard/${slug}`);
	await inspectBoth(page, info, `project-details-${info.project.name}`);
	const confirm = page.getByLabel(`Write ${slug} to confirm`);
	await confirm.fill('something else');
	await page.getByRole('button', { name: 'Delete project' }).click();
	await agree(page, 'Delete project');
	await expect(confirm).toHaveAttribute('aria-invalid', 'true');
	await confirm.fill(slug);
	await page.getByRole('button', { name: 'Delete project' }).click();
	await agree(page, 'Delete project');
	await expect(page).toHaveURL('/dashboard');
	await expect(page.getByRole('heading', { name: 'You have no projects yet' })).toBeVisible();
	expect((await page.request.get(`/v1/projects/${slug}`)).status()).toBe(404);
	expect((await page.goto(`/projects/${slug}`))!.status()).toBe(404);
	// The address is free again.
	await createProject(page, slug, `${title} once more`);
});

test('news arrive while a page is open', async ({ browser, page }) => {
	const id = unique();
	const slug = `live-${id}`;
	await signIn(page, `live${id}`);
	await createProject(page, slug, `Live ${id}`);
	const other = await browser.newContext({ storageState: await page.context().storageState() });
	const looking = await other.newPage();
	await open(looking, `/projects/${slug}`);
	await expect(looking.locator('html')).toHaveAttribute('data-live', '', { timeout: 15_000 });
	// What somebody has chosen and not saved outlives the news.
	const editing = await other.newPage();
	await open(editing, `/dashboard/${slug}/tags`);
	const choice = editing.getByRole('checkbox', { name: 'Adventure', exact: true }).first();
	await choice.check();
	await expect(editing.locator('html')).toHaveAttribute('data-live', '');
	await open(page, `/dashboard/${slug}`);
	await page.getByLabel('Title').fill(`Renamed ${id}`);
	await page.getByRole('button', { name: 'Save' }).first().click();
	await expect(looking.getByRole('heading', { level: 1 })).toHaveText(`Renamed ${id}`, { timeout: 15_000 });
	await editing.waitForTimeout(2000);
	await expect(choice).toBeChecked();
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
	await page.getByRole('button', { name: 'Send invitation' }).click();
	await expect(name).toHaveAccessibleDescription('Nobody here has that user name.');
	await name.fill(`Helper${id}`);
	await page.getByRole('button', { name: 'Send invitation' }).click();
	const share = (who: string) => page.getByRole('spinbutton', { name: `Share of ${who}${id} in percent` });
	await expect(share('helper')).toHaveValue('0');
	// Only invited so far: no drafts until they accept.
	await expect(page.getByText('Invited', { exact: true })).toBeVisible();
	await expect(share('helper')).not.toBeEditable();
	expect((await helper.goto(`/dashboard/${slug}`))!.status()).toBe(404);
	await open(helper, '/dashboard');
	await inspectBoth(helper, info, `invitation-${info.project.name}`);
	await helper.getByRole('button', { name: `Accept Team ${id}` }).click();
	await expect(
		main(helper)
			.getByRole('heading', { name: `Team ${id}` })
			.getByRole('link')
	).toBeVisible();
	await page.reload();
	await expect(page.getByText('Invited', { exact: true })).toHaveCount(0);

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
	// The details are the first page of a project, but not for an uploader.
	await expect(helper).toHaveURL(`/dashboard/${slug}/versions`);
	await expect(main(helper).getByRole('link', { name: 'Details' })).toHaveCount(0);
	for (const path of ['team', 'tags', 'images'])
		expect((await helper.goto(`/dashboard/${slug}/${path}`))!.status()).toBe(404);

	await page.getByRole('button', { name: `Remove helper${id}` }).click();
	await agree(page, 'Remove');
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
	await main(page).getByRole('link', { name: 'Statistics' }).click();
	// Days that have ended are counted, also when nobody came.
	for (const name of ['Downloads', 'Page views'])
		await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
	await expect(page.getByRole('table').getByRole('row').nth(1)).toContainText(/20\d\d.*0.*0/);
	await inspectBoth(page, info, `stats-${info.project.name}`);
	// The way to a new version is there on every tab, but not on its own page.
	await main(page).getByRole('link', { name: 'New version' }).click();
	await expect(page.getByRole('heading', { name: 'New version' })).toBeVisible();
	await expect(main(page).getByRole('link', { name: 'New version' })).toHaveCount(0);
	await main(page).getByRole('link', { name: 'All projects' }).click();
	const row = main(page).getByRole('listitem').filter({ hasText: 'A better name' });
	await expect(row).toContainText('Draft');
	await expect(row).toContainText('Downloads');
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

test('sign out other devices', async ({ page, browser }, info) => {
	const name = `roams${unique()}`;
	await signIn(page, name, '/settings/security');
	const devices = main(page).getByRole('list', { name: 'Where you are signed in' }).getByRole('listitem');
	await expect(devices).toHaveCount(1);
	await expect(devices).toContainText('This device');
	await expect(devices).toContainText(/ on /);
	await expect(page.getByRole('button', { name: 'Sign out all other devices' })).toHaveCount(0);

	const others: Page[] = [];
	for (const userAgent of [
		'Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) Version/18.5 Mobile/15E148 Safari/604.1',
		'Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0',
		'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/140.0.0.0 Safari/537.36'
	]) {
		const other = await (await browser.newContext({ userAgent })).newPage();
		await signIn(other, name, '/settings');
		await other.waitForURL('/settings');
		others.push(other);
	}
	const signedOut = async (other: Page) => {
		await other.goto('/settings');
		return new URL(other.url()).pathname === '/signin';
	};
	await open(page, '/settings/security');
	await expect(devices).toHaveCount(4);
	await expect(devices.first()).toContainText('This device');
	await inspectBoth(page, info, `sessions-${info.project.name}`);

	await page.getByRole('button', { name: 'Sign out Safari on iPhone' }).click();
	await expect(devices).toHaveCount(3);
	expect(await Promise.all(others.map(signedOut))).toEqual([true, false, false]);

	await page.getByRole('button', { name: 'Sign out all other devices' }).click();
	await agree(page, 'Sign out all');
	await expect(devices).toHaveCount(1);
	expect(await Promise.all(others.map(signedOut))).toEqual([true, true, true]);
	await page.reload();
	await expect(devices).toContainText('This device');
	for (const other of others) await other.context().close();
});

test('one account, several providers', async ({ page }, info) => {
	const [name, other] = [`many${unique()}`, `other${unique()}`];
	const linked = (provider: string) =>
		main(page).getByRole('listitem').filter({ hasText: provider }).getByText('Linked', { exact: true });
	await signIn(page, name, '/settings/accounts');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await expect(linked('GitHub')).toBeVisible();
	// The only way in stays.
	await expect(page.getByRole('button', { name: 'Unlink GitHub' })).toHaveCount(0);
	await page.getByRole('button', { name: 'Link Discord' }).click();
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.getByText('You cancelled at Discord. Nothing was linked.')).toBeVisible();
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByRole('button', { name: 'Link Discord' }).click();
	await page.getByLabel('Sign in as').fill(other);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.getByText('Discord is linked.')).toBeVisible();
	await expect(linked('Discord')).toBeVisible();
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await inspectBoth(page, info, `accounts-${info.project.name}`);
	await page.getByRole('button', { name: 'Unlink GitHub' }).click();
	await agree(page, 'Unlink');
	await expect(linked('GitHub')).toHaveCount(0);

	// Discord alone now leads to the same account.
	await page.context().clearCookies();
	await page.goto('/signin?next=%2Fsettings');
	await page.getByRole('link', { name: 'Continue with Discord' }).click();
	await page.getByLabel('Sign in as').fill(other);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.getByLabel('User name', { exact: true })).toHaveValue(name);
});

test('API tokens are shown once', async ({ page, playwright }, info) => {
	await signIn(page, `robot${unique()}`, '/settings/tokens');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByLabel('Name', { exact: true }).fill('build server');
	await page.getByRole('button', { name: 'Create token' }).click();
	await expect(page.getByText('Choose at least one.')).toBeVisible();
	await expect(page.getByLabel('Name', { exact: true })).toHaveValue('build server');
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
	await agree(page, 'Revoke');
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
	await agree(page, 'Delete account');
	await expect(confirm).toHaveAccessibleDescription(`Write ${name} to delete this account.`);
	await confirm.fill(name);
	await page.getByRole('button', { name: 'Delete account' }).click();
	await agree(page, 'Delete account');
	await expect(page).toHaveURL('/');
	await expect(page.getByRole('banner').getByRole('link', { name: 'Sign in' })).toBeVisible();
	expect((await page.context().cookies()).filter((c) => c.name === '__Host-session')).toEqual([]);
});

test('strangers are sent to sign in, and the menu fits the role', async ({ page }) => {
	for (const path of ['/dashboard', '/settings/tokens', '/moderation', `/projects/${SLUG}/report`]) {
		await page.goto(path);
		await expect(page).toHaveURL(`/signin?next=${encodeURIComponent(path)}`);
	}
	await signIn(page, `plain${unique()}`);
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	const nav = await menu(page);
	await expect(nav.getByRole('link', { name: 'Your projects' })).toBeVisible();
	await expect(nav.getByRole('link', { name: 'Moderation' })).toHaveCount(0);
	await expect((await account(page)).getByRole('link', { name: 'Settings' })).toBeVisible();
	expect((await page.goto('/moderation'))!.status()).toBe(404);
});

test('with the keyboard: every control can be reached and seen, and a project created', async ({ page }) => {
	const id = unique();
	await signIn(page, `keys${id}`, '/dashboard/new');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await combo(page, 'Type').focus();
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
		...['/dashboard', base, `${base}/versions`, `${base}/images`, `${base}/team`, `${base}/versions/new`],
		...[
			'/settings',
			'/settings/accounts',
			'/settings/security',
			'/settings/tokens',
			'/revenue',
			'/notifications'
		],
		...[`/projects/${SLUG}/report`]
	]) {
		await open(page, path);
		// One stop per control; a group of radio buttons is one.
		const expected = await page.evaluate(() => {
			const all = [
				...document.querySelectorAll<HTMLElement>(
					'main :is(a[href], button, input, select, textarea, summary, [tabindex="0"])'
				)
			].filter((e) => e.checkVisibility() && !e.matches(':disabled, [type=hidden], [tabindex="-1"]'));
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
					// A number is outlined together with its two buttons, a row through its link's ::after.
					seen:
						[getComputedStyle(e), getComputedStyle(e.parentElement!), getComputedStyle(e, '::after')].some(
							(style) => style.outlineStyle !== 'none'
						) &&
						box.bottom > 0 &&
						box.top < innerHeight,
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
		await combo(page, 'License').fill('MIT');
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
		await page.getByRole('checkbox', { name: 'Fabric', exact: true }).check();
		await page.getByRole('checkbox', { name: '1.21.4', exact: true }).check();
		await page.getByRole('button', { name: 'Continue to the file' }).click();
		await expect(page.getByText('Uploading needs JavaScript')).toBeVisible();
	});
});
