import { expect, type Page } from '@playwright/test';
import {
	agree,
	choose,
	combo,
	createProject,
	filter,
	inspectBoth,
	main,
	moderator,
	open,
	person,
	reveal,
	signIn,
	test,
	unique
} from './helpers.ts';

const icon = (path: string) => `<svg viewBox="0 0 16 16"><path d="${path}" fill="currentColor"/></svg>`;

test('an administrator adds, changes and deletes entries of the lists', async ({ browser, page }, info) => {
	test.setTimeout(300_000);
	const id = unique();
	const [name, loader] = [`Loader ${id}`, `loader-${id}`];
	const shot = (on: Page, what: string) => inspectBoth(on, info, `${what}-${info.project.name}`);
	expect((await page.goto('/admin/tags/loaders'))?.url()).toMatch(/signin/);
	const admin = await moderator(browser, `lists${id}`, 'admin');
	await open(admin, '/admin/tags');
	await expect(admin).toHaveURL('/admin/tags/loaders');
	await shot(admin, 'admin-loaders');

	// A loader, with an icon. What could run is refused, and what was written stays.
	await main(admin).getByRole('link', { name: 'Add loader' }).click();
	await shot(admin, 'admin-loader-new');
	await admin.getByLabel('Name', { exact: true }).fill(name);
	await admin.getByLabel('Icon').fill('<svg viewBox="0 0 16 16"><script>alert(1)</script></svg>');
	await admin.getByRole('checkbox', { name: 'Mods', exact: true }).check();
	await admin.getByLabel('Position').fill('9000');
	await admin.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(admin.getByLabel('Icon')).toHaveAttribute('aria-invalid', 'true');
	await expect(admin.getByLabel('Name', { exact: true })).toHaveValue(name);
	await admin.getByLabel('Icon').fill(icon('M2 2h12v12H2z'));
	await admin.getByRole('button', { name: 'Add', exact: true }).click();
	const row = main(admin).getByRole('listitem').filter({ hasText: name });
	await expect(row).toBeVisible();
	await expect(admin.getByRole('dialog')).toHaveCount(0);
	await expect(row.locator('svg path[d="M2 2h12v12H2z"]')).toHaveCount(1);

	// People can choose it at once.
	await open(page, '/search');
	await filter(page, name);
	await page.waitForURL(new RegExp(`loader=${loader}`));

	await row.getByRole('link', { name: 'Edit' }).click();
	await expect(admin.getByRole('heading', { name: `Edit ${name}` })).toBeVisible();
	await admin.getByLabel('Name', { exact: true }).fill(`${name} two`);
	await admin.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(row).toContainText(`${name} two`);
	await expect(admin.getByRole('dialog')).toHaveCount(0);
	await row.getByRole('button', { name: `Delete ${name} two` }).click();
	await agree(admin, 'Delete');
	await expect(row).toHaveCount(0);
	await open(page, '/search');
	await expect(page.getByRole('checkbox', { name: `${name} two`, includeHidden: true })).toHaveCount(0);

	// A version; far down, so that it is in nobody's way.
	await main(admin).getByRole('link', { name: 'Minecraft versions' }).click();
	const version = `1.0-${id}`;
	await main(admin).getByRole('link', { name: 'Add Minecraft version' }).click();
	await admin.getByLabel('Version', { exact: true }).fill('1.21.4');
	await admin.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(admin.getByLabel('Version', { exact: true })).toHaveAttribute('aria-invalid', 'true');
	await shot(admin, 'admin-versions');
	await admin.getByLabel('Version', { exact: true }).fill(version);
	await admin.getByLabel('Position').fill('9000');
	await admin.getByRole('button', { name: 'Add', exact: true }).click();
	await expect(admin.getByRole('dialog')).toHaveCount(0);
	await open(page, '/search');
	await filter(page, version);
	await page.waitForURL(new RegExp(`game_version=${version}`));
	await open(admin, `/admin/tags/versions?edit=${version}`);
	await admin.getByLabel('Version', { exact: true }).fill(`${version}-b`);
	await admin.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(admin.getByRole('dialog')).toHaveCount(0);
	const answer = await admin.request.get('/v1/tags');
	const ids = (await answer.json()).items.map((t: { id: string }) => t.id);
	expect(ids).toContain(`${version}-b`);
	expect(ids).not.toContain(version);
	await admin.getByPlaceholder('Find a Minecraft version').fill(version);
	// The box above the list leaves only what was looked for.
	await expect(main(admin).getByRole('button', { name: /^Delete/ })).toHaveCount(1);
	await admin.getByRole('button', { name: `Delete ${version}-b` }).click();
	await agree(admin, 'Delete');
	await expect(admin.getByRole('button', { name: `Delete ${version}-b` })).toHaveCount(0);

	for (const [what, one] of [
		['Categories', 'category'],
		['Content disclosures', 'content disclosure']
	] as const) {
		await main(admin).getByRole('link', { name: what }).click();
		await main(admin)
			.getByRole('link', { name: `Add ${one}` })
			.click();
		await admin.getByLabel('Name', { exact: true }).fill(`${what} ${id}`);
		await admin.getByLabel('Position').fill('9000');
		await admin.getByRole('button', { name: 'Add', exact: true }).click();
		await expect(admin.getByRole('dialog')).toHaveCount(0);
		await shot(admin, `admin-${what.split(' ')[0]!.toLowerCase()}`);
		await admin.getByRole('button', { name: `Delete ${what} ${id}` }).click();
		await agree(admin, 'Delete');
		await expect(admin.getByRole('button', { name: `Delete ${what} ${id}` })).toHaveCount(0);
	}
});

test('a project has categories, disclosures and an organization', async ({ browser, page }, info) => {
	test.setTimeout(300_000);
	const id = unique();
	const slug = `tagged-${id}`;
	const shot = (on: Page, what: string) => inspectBoth(on, info, `${what}-${info.project.name}`);
	await signIn(page, `tagger${id}`, '/dashboard');
	await createProject(page, slug, `Tagged ${id}`);

	await main(page).getByRole('link', { name: 'Tags' }).click();
	const categories = page.getByRole('group', { name: 'Categories', exact: true });
	const featured = page.getByRole('group', { name: /^Featured categories/ });
	const names = ['Adventure', 'Magic', 'Mobs', 'Utility'];
	for (const name of names) await categories.getByRole('checkbox', { name }).check();
	for (const name of names.slice(1)) await featured.getByRole('checkbox', { name }).check();
	await expect(featured.getByRole('checkbox', { name: 'Adventure' })).toBeDisabled();
	await page.getByRole('button', { name: 'Save categories' }).click();
	await expect(page.getByText('Categories saved')).toBeVisible();
	await page.getByRole('checkbox', { name: /^Sends data/ }).check();
	await page.getByLabel('More about: Sends data').fill('Asks a server for the weather.');
	await page.getByRole('button', { name: 'Save disclosures' }).click();
	await expect(page.getByText('Disclosures saved')).toBeVisible();
	await page.reload();
	await expect(page.getByLabel('More about: Sends data')).toHaveValue('Asks a server for the weather.');
	await expect(featured.getByRole('checkbox', { checked: true })).toHaveCount(3);
	await shot(page, 'project-tags');

	await open(page, `/projects/${slug}`);
	const about = page.getByRole('complementary', { name: 'About this project' });
	await expect(about).toContainText('Asks a server for the weather.');
	// The featured ones come first.
	await expect(about).toContainText(/Magic\s*Mobs\s*Utility\s*Adventure/);
	await shot(page, 'project-tagged');

	// An organization of two.
	const club = `club-${id}`;
	await open(page, '/organizations');
	await shot(page, 'organizations-empty');
	await main(page).getByRole('link', { name: 'New organization' }).click();
	await page.getByLabel('Address').fill(club);
	await page.getByLabel('Name', { exact: true }).fill(`Club ${id}`);
	await page.getByLabel('Summary').fill('Made by a test');
	await shot(page, 'organization-new');
	await page.getByRole('button', { name: 'Create organization' }).click();
	await expect(page).toHaveURL(`/organizations/${club}/settings`);
	const manage = page.getByRole('navigation', { name: 'Manage organization' });
	await shot(page, 'organization-settings');
	await manage.getByRole('link', { name: 'Projects' }).click();
	await main(page).getByRole('link', { name: 'Bring in a project' }).click();
	await choose(page, 'Project', `Tagged ${id}`);
	await page.getByRole('button', { name: 'Bring in' }).click();
	await expect(
		main(page)
			.getByRole('listitem')
			.filter({ hasText: `Tagged ${id}` })
	).toBeVisible();

	const friend = await person(browser, `friend${id}`);
	expect((await friend.request.get(`/dashboard/${slug}`)).status()).toBe(404);
	await shot(page, 'organization-projects');
	// One made there belongs to it from the start.
	await main(page).getByRole('link', { name: 'New project' }).click();
	await expect(combo(page, 'Belongs to')).toContainText(`Club ${id}`);
	await page.getByLabel('Address').fill(`made-${id}`);
	await page.getByLabel('Title').fill(`Made ${id}`);
	await page.getByLabel('Summary').fill('Made in an organization');
	await combo(page, 'License').fill('MIT');
	await shot(page, 'organization-new-project');
	await page.getByRole('button', { name: 'Create project' }).click();
	await expect(page).toHaveURL(`/dashboard/made-${id}`);
	await open(page, `/organizations/${club}/settings/projects`);
	await expect(main(page).getByRole('link', { name: `Made ${id}` })).toBeVisible();
	await manage.getByRole('link', { name: 'Members' }).click();
	await main(page).getByRole('link', { name: 'Invite somebody' }).click();
	// What changes elsewhere must not close a dialog that nothing was typed into yet.
	const elsewhere = await page.context().newPage();
	await open(elsewhere, `/organizations/${club}/settings`);
	await elsewhere.getByRole('button', { name: 'Save details' }).click();
	await elsewhere.waitForTimeout(2000);
	await elsewhere.close();
	await expect(page.getByRole('dialog')).toBeVisible();
	await page.getByLabel('User name').fill(`nobody${id}`);
	await page.getByRole('button', { name: 'Send invitation' }).click();
	await expect(page.getByLabel('User name')).toHaveAttribute('aria-invalid', 'true');
	await page.getByLabel('User name').fill(`friend${id}`);
	await page.getByRole('button', { name: 'Send invitation' }).click();
	// Roles change in a dialog.
	const friends = main(page)
		.getByRole('listitem')
		.filter({ hasText: `friend${id}` });
	await expect(friends).toContainText('Uploader');
	await friends.getByRole('link', { name: `Role of friend${id}` }).click();
	await page.getByRole('radio', { name: 'Viewer' }).check();
	await page.getByRole('button', { name: 'Save role' }).click();
	await expect(friends).toContainText('Viewer');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await shot(page, 'organization-members');
	await open(friend, '/organizations');
	await shot(friend, 'organizations-invited');
	await friend.getByRole('button', { name: `Accept Club ${id}` }).click();
	await expect(friend.getByRole('button', { name: `Leave Club ${id}` })).toBeVisible();
	// The role in the organization is a role in its project, but not one that manages.
	expect((await friend.request.get(`/dashboard/${slug}`)).status()).toBe(200);
	expect((await friend.request.get(`/organizations/${club}/settings`)).status()).toBe(404);
	await open(friend, `/organizations/${club}`);
	await expect(friend.getByRole('link', { name: new RegExp(`^friend${id}`) })).toBeVisible();
	await shot(friend, 'organization');

	await manage.getByRole('link', { name: 'Details' }).click();
	await page.getByRole('button', { name: `Dissolve Club ${id}` }).click();
	await agree(page, 'Dissolve');
	await expect(page).toHaveURL('/organizations');
	expect((await friend.request.get(`/dashboard/${slug}`)).status()).toBe(404);
	expect((await page.request.get(`/dashboard/${slug}`)).status()).toBe(200);
});

test('every loader and side has an icon', async ({ page }) => {
	await open(page, '/search');
	const toggle = page.getByRole('button', { name: /^Filters/ });
	if (await toggle.isVisible()) await toggle.click();
	for (const name of ['Fabric', 'NeoForge', 'Forge', 'Quilt', 'Paper', 'Spigot']) {
		await reveal(page, name);
		const box = page.getByRole('checkbox', { name, exact: true });
		await expect(page.locator('label').filter({ has: box }).locator('svg')).toHaveCount(1);
	}
	for (const name of ['Client', 'Server', 'Client and server']) {
		const box = page.getByRole('checkbox', { name, exact: true });
		await expect(page.locator('label').filter({ has: box }).locator('svg')).toHaveCount(1);
	}
});
