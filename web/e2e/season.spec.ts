import { expect } from '@playwright/test';
import { inspectBoth, main, moderator, open, test, unique } from './helpers.ts';

test('an administrator turns the seasons on and off, and a visitor stops the snow', async ({
	browser,
	page
}, info) => {
	test.setTimeout(240_000);
	const admin = await moderator(browser, `season${unique()}`, 'admin');
	const change = async (data: object) => {
		const { csrf_token } = await (await admin.request.get('/v1/me')).json();
		const headers = { 'x-csrf-token': csrf_token };
		expect((await admin.request.patch('/v1/season', { headers, data })).status()).toBe(200);
	};
	const sky = page.locator('.sky');
	const flakes = page.locator('.sky i');
	const button = page.getByRole('banner').getByRole('link', { name: 'Sign in' });
	const colour = () => button.evaluate((el) => getComputedStyle(el).backgroundColor);
	await open(admin, '/admin/seasons');
	await open(page, '/about');
	const seen = [await colour()];
	const coats: (string | null)[] = [];
	try {
		for (const [id, name, drift, thing] of [
			['snow', 'Snow', 'Snow', 'snowman'],
			['lunar', 'Lunar', 'Lanterns', 'lantern-post'],
			['spring', 'Spring', 'Petals', 'picnic'],
			['summer', 'Summer', 'Fireflies', 'umbrella'],
			['autumn', 'Autumn', 'Leaves', 'pumpkin'],
			['newyear', 'New Year', 'Confetti', 'firework'],
			['ramadan', 'Ramadan', 'Stars', 'crescent'],
			['earth', 'Earth Day', 'Seedlings', 'globe'],
			['minecraft', 'Minecraft birthday', 'Blocks', 'pickaxe'],
			['anniversary', 'ModKitsu birthday', 'Sparks', 'fox-flag'],
			['halloween', 'Halloween', 'Bats', 'jack-o-lantern']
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
			// Things that belong to the season stand in the landscape.
			await expect(sky.locator(`[data-object="${thing}"]`).first()).toBeAttached();
			// The buttons and the fox are dressed as well, each time in another way.
			seen.push(await colour());
			expect(new Set(seen).size).toBe(seen.length);
			await inspectBoth(page, info, `season-${id}`);
			await open(page, '/signin');
			await expect(main(page).locator('[data-wears]')).toHaveAttribute('data-wears', id);
			await inspectBoth(page, info, `season-${id}-panel`);
			// The one that walks along the bottom of the page, too, in clothes of its own.
			await open(page, '/charts');
			const out = page.getByRole('button', { name: 'Mascot', exact: true });
			await out.click(); // tests begin with the fox at home
			const walker = page.locator('.fox > button');
			const dressed = walker.locator('img');
			await expect(dressed).toHaveAttribute('data-wears', id);
			await expect
				.poll(() => dressed.evaluate((img: HTMLImageElement) => img.naturalWidth))
				.toBeGreaterThan(0);
			// Some borrow the clothes of another season until there is a model for them.
			if (['snow', 'lunar', 'spring', 'summer', 'autumn'].includes(id!))
				coats.push(await dressed.getAttribute('src'));
			expect(new Set(coats).size).toBe(coats.length);
			await out.click();
			await expect(walker).toHaveCount(0);
		}
		await inspectBoth(admin, info, 'admin-seasons');

		// It is each visitor's choice whether anything moves, and it is remembered.
		await page.getByRole('button', { name: 'Bats', exact: true }).click();
		await expect(flakes).toHaveCount(0);
		await open(page, '/search');
		await expect(sky).toHaveAttribute('data-season', 'halloween');
		await expect(page.getByRole('button', { name: 'Bats', exact: true })).toHaveAttribute(
			'aria-pressed',
			'false'
		);
		await expect(flakes).toHaveCount(0);
		await page.getByRole('button', { name: 'Bats', exact: true }).click();
		await expect(flakes).toHaveCount(36);
		await page.emulateMedia({ reducedMotion: 'reduce' });
		await expect(flakes.first()).toBeHidden();

		await main(admin).getByRole('button', { name: 'Turn off Halloween' }).click();
		await expect(main(admin).getByRole('button', { name: /^Turn off/ })).toHaveCount(0);
		await open(page, '/about');
		await expect(sky).toHaveAttribute('data-season', 'none');
		await expect(flakes).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Bats', exact: true })).toHaveCount(0);

		// By the date. Periods around today, whatever day this runs.
		const day = (days: number) => new Date(Date.now() + days * 86_400_000).toJSON().slice(5, 10);
		await change({ periods: [{ season: 'spring', starts: day(-2), ends: day(2) }] });
		await open(admin, '/admin/seasons');
		await main(admin).getByRole('button', { name: 'Turn on the schedule' }).click();
		await expect(main(admin).getByText('Now: Spring.')).toBeVisible();
		// Nothing to choose by hand meanwhile.
		await expect(main(admin).getByRole('button', { name: 'Turn on Snow' })).toHaveCount(0);
		await open(page, '/about');
		await expect(sky).toHaveAttribute('data-season', 'spring');
		await main(admin).getByText('Change the dates').click();
		const first = main(admin).getByRole('group', { name: 'Spring' }).getByLabel('First day', { exact: true });
		await first.fill('');
		await main(admin).getByRole('button', { name: 'Save dates' }).click();
		await expect(main(admin).getByRole('alert')).toContainText('the first and the last day of spring');
		// What was wrong can be put right where it stands.
		await first.fill(String(Number(day(-2).slice(3))));
		await inspectBoth(admin, info, 'admin-seasons-schedule');
		await main(admin).getByRole('button', { name: 'Save dates' }).click();
		await expect(admin.getByText('Dates saved')).toBeVisible();
		await change({ periods: [{ season: 'spring', starts: day(5), ends: day(9) }] });
		await open(admin, '/admin/seasons');
		await expect(main(admin).getByText('Now: no season.')).toBeVisible();
		await open(page, '/about');
		await expect(sky).toHaveAttribute('data-season', 'none');
		await main(admin).getByRole('button', { name: 'Turn off the schedule' }).click();
		await expect(main(admin).getByRole('button', { name: 'Turn on Snow' })).toBeVisible();
	} finally {
		// Whatever went wrong, the next run begins without a season.
		await change({
			...{ chosen: 'none', scheduled: false },
			periods: [
				{ season: 'snow', starts: '12-01', ends: '02-29' },
				{ season: 'lunar', starts: '02-06', ends: '02-20' },
				{ season: 'halloween', starts: '10-18', ends: '10-31' },
				{ season: 'newyear', starts: '12-27', ends: '01-02' },
				{ season: 'ramadan', starts: '02-08', ends: '03-12' },
				{ season: 'earth', starts: '04-20', ends: '04-22' },
				{ season: 'minecraft', starts: '05-15', ends: '05-19' },
				{ season: 'anniversary', starts: '12-25', ends: '12-26' },
				{ season: 'spring', starts: '03-01', ends: '05-31' },
				{ season: 'summer', starts: '06-01', ends: '08-31' },
				{ season: 'autumn', starts: '09-01', ends: '11-30' }
			]
		});
	}
});
