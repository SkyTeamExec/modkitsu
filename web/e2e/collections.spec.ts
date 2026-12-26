import { expect } from '@playwright/test';
import { agree, inspectBoth, main, open, person, signIn, test, unique } from './helpers.ts';

const { SLUG = '' } = process.env;

test('a project is kept in a collection, which a link shares', async ({ browser, page }, info) => {
	test.setTimeout(240_000);
	const id = unique();
	const shot = (what: string) => inspectBoth(page, info, `${what}-${info.project.name}`);
	await signIn(page, `keeper${id}`, '/library/collections');
	await page.waitForURL('/library/collections');
	await main(page).getByRole('link', { name: 'New collection' }).click();
	await page.getByLabel('Name', { exact: true }).fill(`Evenings ${id}`);
	await shot('collection-new');
	await page.getByRole('button', { name: 'Create collection' }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);

	// The bookmark puts a project in.
	await open(page, `/projects/${SLUG}`);
	await main(page).getByRole('link', { name: /^Save/ }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();
	await shot('collection-save');
	await dialog.getByText(`Evenings ${id}`).click();
	await expect(async () => {
		await open(page, '/library/collections');
		await expect(main(page).getByText('1 project', { exact: true })).toBeVisible({ timeout: 1000 });
	}).toPass({ timeout: 20_000 });
	await shot('collections');
	await main(page)
		.getByRole('link', { name: `Evenings ${id}` })
		.click();
	await expect(main(page).getByRole('link', { name: 'Deep Dread' }).first()).toBeVisible();
	const address = new URL(page.url()).pathname;

	// Nobody else sees it before it is shared.
	const friend = await person(browser, `friend${id}`);
	expect((await friend.goto(address))!.status()).toBe(404);
	await main(page).getByRole('link', { name: 'Edit or share' }).click();
	await page.getByRole('radio', { name: /^Unlisted/ }).check();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(main(page).getByRole('button', { name: 'Copy link' })).toBeVisible();
	await shot('collection');
	expect((await friend.goto(address))!.status()).toBe(200);
	await expect(main(friend).getByRole('heading', { level: 1 })).toHaveText(`Evenings ${id}`);
	await expect(main(friend).getByRole('button', { name: /^Take out/ })).toHaveCount(0);

	await main(page)
		.getByRole('button', { name: /^Take out/ })
		.click();
	await expect(main(page).getByRole('heading', { name: 'Nothing in it yet' })).toBeVisible();
	await main(page)
		.getByRole('button', { name: /^Delete/ })
		.click();
	await agree(page, 'Delete');
	await page.waitForURL('/library/collections');
	expect((await friend.goto(address))!.status()).toBe(404);
});
