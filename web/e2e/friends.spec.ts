import { expect } from '@playwright/test';
import { agree, inspectBoth, main, open, person, signIn, test, unique } from './helpers.ts';

test('ask, hear of it, accept and remove', async ({ browser, page }, info) => {
	const id = unique();
	const [me, you] = [`amy${id}`, `ben${id}`];
	const shot = (name: string) => inspectBoth(page, info, `${name}-${info.project.name}`);
	await signIn(page, me, '/friends');
	const other = await person(browser, you, '/friends');

	await expect(main(page).getByText('No friends yet')).toBeVisible();
	await shot('friends-none');
	await page.getByRole('button', { name: 'Add friend' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Their ModKitsu user name').fill(`nobody${id}`);
	await dialog.getByRole('button', { name: 'Send request' }).click();
	await expect(dialog.getByRole('alert')).toBeVisible(); // it stays to say why
	await dialog.getByLabel('Their ModKitsu user name').fill(you);
	await dialog.getByRole('button', { name: 'Send request' }).click();
	await expect(dialog).toHaveCount(0);
	await page.getByRole('button', { name: /^Requests/ }).click();
	await expect(main(page).getByText('Has not answered yet')).toBeVisible();

	// The inbox says it, and leads to the request.
	await expect(async () => {
		await open(other, '/notifications');
		await main(other).getByRole('link', { name: 'Somebody asks to be your friend' }).click({ timeout: 2000 });
	}).toPass({ intervals: [1000], timeout: 60_000 });
	await expect(other).toHaveURL('/friends');
	await other.getByRole('button', { name: /^Requests/ }).click();
	await other.getByRole('button', { name: 'Accept' }).click();
	await expect(main(other).getByText('No requests waiting')).toBeVisible();

	await open(page, '/friends');
	await expect(main(page).getByRole('link', { name: you })).toBeVisible();
	await shot('friends-one');
	await page.getByRole('button', { name: `More about ${you}` }).click();
	await page.getByRole('button', { name: 'Remove' }).click();
	await agree(page, 'Remove');
	await expect(main(page).getByText('No friends yet')).toBeVisible();
	await other.context().close();
});

test('the footer leads on, and a changed theme stays', async ({ page }, info) => {
	await open(page, '/');
	const footer = page.getByRole('contentinfo');
	await expect(footer.getByRole('link', { name: 'Discord' })).toHaveAttribute('href', /discord/);
	await expect(footer.getByRole('link', { name: 'GitHub' })).toHaveAttribute('href', /github\.com/);
	await expect(footer.getByText(/not .*(affiliated|official|approved)/i)).toBeVisible();

	const dark = () =>
		page.evaluate(() => getComputedStyle(document.documentElement).colorScheme.startsWith('dark'));
	const before = await dark();
	await page.getByRole('button', { name: 'Switch between light and dark' }).click();
	await expect.poll(dark).toBe(!before);
	// The curtain is gone when it is done.
	await expect(page.locator('html')).not.toHaveAttribute('data-move', 'theme');
	await page.reload();
	await expect.poll(dark).toBe(!before);
	await inspectBoth(page, info, `footer-${info.project.name}`);
});
