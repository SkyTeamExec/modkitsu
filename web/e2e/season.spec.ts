import { expect } from '@playwright/test';
import { inspectBoth, main, moderator, open, test, unique } from './helpers.ts';

test('an administrator turns the seasons on and off, and a visitor stops the snow', async ({
	browser,
	page
}, info) => {
	test.setTimeout(240_000);
	const admin = await moderator(browser, `season${unique()}`, 'admin');
	const sky = page.locator('.sky');
	const flakes = page.locator('.sky i');
	const button = page.getByRole('banner').getByRole('link', { name: 'Sign in' });
	const colour = () => button.evaluate((el) => getComputedStyle(el).backgroundColor);
	await open(admin, '/admin/seasons');
	await open(page, '/about');
	const seen = [await colour()];
	try {
		for (const [id, name, drift] of [
			['snow', 'Snow', 'Snow'],
			['spring', 'Spring', 'Petals'],
			['summer', 'Summer', 'Fireflies'],
			['autumn', 'Autumn', 'Leaves']
		] as const) {
			await main(admin)
				.getByRole('button', { name: `Turn on ${name}` })
				.click();
			await expect(main(admin).getByRole('button', { name: `Turn off ${name}` })).toBeVisible();
			// One at a time.
			await expect(main(admin).getByRole('button', { name: /^Turn off/ })).toHaveCount(1);
			await open(page, '/about');
			await expect(sky).toHaveAttribute('data-season', id);
			await expect(page.getByRole('button', { name: drift, exact: true })).toHaveAttribute(
				'aria-pressed',
				'true'
			);
			await expect(flakes).toHaveCount(36);
			// The buttons and the fox are dressed as well, each time in another way.
			seen.push(await colour());
			expect(new Set(seen).size).toBe(seen.length);
			await inspectBoth(page, info, `season-${id}`);
			await open(page, '/signin');
			await expect(main(page).locator('[data-wears]')).toHaveAttribute('data-wears', id);
			await inspectBoth(page, info, `season-${id}-panel`);
		}
		await inspectBoth(admin, info, 'admin-seasons');

		// It is each visitor's choice whether anything moves, and it is remembered.
		await page.getByRole('button', { name: 'Leaves', exact: true }).click();
		await expect(flakes).toHaveCount(0);
		await open(page, '/search');
		await expect(sky).toHaveAttribute('data-season', 'autumn');
		await expect(page.getByRole('button', { name: 'Leaves', exact: true })).toHaveAttribute(
			'aria-pressed',
			'false'
		);
		await expect(flakes).toHaveCount(0);
		await page.getByRole('button', { name: 'Leaves', exact: true }).click();
		await expect(flakes).toHaveCount(36);
		await page.emulateMedia({ reducedMotion: 'reduce' });
		await expect(flakes.first()).toBeHidden();

		await main(admin).getByRole('button', { name: 'Turn off Autumn' }).click();
		await expect(main(admin).getByRole('button', { name: /^Turn off/ })).toHaveCount(0);
		await open(page, '/about');
		await expect(sky).toHaveAttribute('data-season', 'none');
		await expect(flakes).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Leaves', exact: true })).toHaveCount(0);
	} finally {
		// Whatever went wrong, the next run begins without a season.
		const { csrf_token } = await (await admin.request.get('/v1/me')).json();
		const headers = { 'x-csrf-token': csrf_token };
		await admin.request.put('/v1/season', { headers, data: { season: 'none' } });
	}
});
