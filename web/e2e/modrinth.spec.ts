import { expect } from '@playwright/test';
import { agree, inspectBoth, main, open, signIn, test, unique } from './helpers.ts';

test('copy a project from Modrinth', async ({ page }, info) => {
	const name = `copy${unique()}`;
	const shot = (what: string) => inspectBoth(page, info, `modrinth-${what}-${info.project.name}`);

	await signIn(page, name, '/dashboard');
	await main(page).getByRole('link', { name: 'Copy from Modrinth' }).click();
	await expect(page.getByRole('heading', { name: 'Link your Modrinth account first' })).toBeVisible();
	await shot('unlinked');
	await main(page).getByRole('link', { name: 'Link Modrinth' }).click();
	await expect(page).toHaveURL('/settings/accounts');
	await page.waitForFunction(() => document.querySelector('#svelte-announcer'));
	await page.getByRole('button', { name: 'Link Modrinth' }).click();
	await page.getByLabel('Sign in as').fill(name);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.getByText('Modrinth is linked.')).toBeVisible();

	// Two are theirs; the shader and the one they only help with are not offered.
	await open(page, '/dashboard/modrinth');
	const items = main(page)
		.getByRole('listitem')
		.filter({ has: page.getByRole('heading', { level: 2 }) });
	await expect(items).toHaveCount(2);
	await shot('list');
	const caves = items.filter({ hasText: 'Caves' });
	const slug = `caves-${unique()}`;
	await caves.getByLabel('Address').fill(slug);
	await caves.getByRole('button', { name: 'Copy Caves' }).click();
	await expect(page.getByText('Caves is copied, with 3 versions.')).toBeVisible();
	await expect(page.getByText('Not known here: 99.9.')).toBeVisible();
	await shot('copied');
	// Taken, which its own field says.
	const pack = items.filter({ hasText: 'pack' });
	await pack.getByLabel('Address').fill(slug);
	await pack.getByRole('button', { name: 'Copy pack' }).click();
	await expect(pack.getByLabel('Address')).toHaveAttribute('aria-invalid', 'true');

	// The files come by themselves, and then every draft can be submitted at once.
	await expect(async () => {
		await open(page, `/dashboard/${slug}`);
		await expect(main(page).getByRole('row').filter({ hasText: 'Draft' })).toHaveCount(3);
		await expect(main(page).getByRole('row').getByRole('cell', { name: '1', exact: true })).toHaveCount(3, {
			timeout: 1000
		});
	}).toPass({ timeout: 60_000 });
	await shot('project');
	await page.getByRole('button', { name: 'Submit all drafts' }).click();
	await agree(page, 'Submit all drafts');
	await expect(page.getByRole('button', { name: 'Submit all drafts' })).toHaveCount(0);
	await expect(main(page).getByRole('row').filter({ hasText: 'Draft' })).toHaveCount(0);
	// The account is new, and yet nobody has to review what Modrinth serves.
	await expect(async () => {
		await page.reload();
		await expect(main(page).getByRole('cell', { name: 'Published', exact: true })).toHaveCount(3, {
			timeout: 1000
		});
	}).toPass({ timeout: 60_000 });
	await main(page).getByRole('link', { name: 'Images' }).click();
	await expect(page.getByRole('button', { name: 'Remove icon' })).toBeVisible();
	await expect(page.getByRole('img', { name: 'Gallery image 1' })).toBeVisible();
});
