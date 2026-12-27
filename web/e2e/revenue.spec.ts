import { expect } from '@playwright/test';
import { agree, inspectBoth, main, open, person, test, unique } from './helpers.ts';

const { ADMIN = '', ADMIN_SESSION = '' } = process.env;

test('a withdrawal is asked for, cancelled, asked for again and sent', async ({ page, baseURL }, info) => {
	// The seeded administrator has a settled month. Both screens share it, so each has its own amount.
	const [amount, receives] = info.project.name === 'mobile' ? ['20.5', '$19.71'] : ['10.25', '$9.85'];
	const taken = `$${Number(amount).toFixed(2)}`;
	const domain = new URL(baseURL!).hostname;
	await page
		.context()
		.addCookies([{ name: '__Host-session', value: ADMIN_SESSION, domain, path: '/', secure: true }]);

	await open(page, '/admin/payouts');
	await main(page).getByRole('link', { name: 'Change PayPal' }).click();
	const paypal = page.getByRole('dialog', { name: 'PayPal' });
	await paypal.getByLabel('Creators can choose it').check();
	await paypal.getByLabel('Fee in percent').fill('3.84');
	await paypal.getByLabel('Lowest fee in dollars').fill('0.25');
	await paypal.getByLabel('Least to withdraw').fill('1');
	await paypal.getByRole('button', { name: 'Save PayPal' }).click();
	await expect(page.getByText('Method saved')).toBeVisible();

	const dialog = page.getByRole('dialog', { name: 'Withdraw' });
	const ask = async () => {
		await open(page, '/revenue');
		await main(page)
			.getByRole('link', { name: /^Withdraw/ })
			.click();
		await dialog.getByRole('radio', { name: /^PayPal/ }).check();
		await dialog.getByRole('button', { name: 'Next' }).click();
		await dialog.getByLabel('Amount in dollars').fill('99999');
		await dialog.getByLabel('PayPal email address').fill('someone@example.com');
		await dialog.getByRole('button', { name: 'Withdraw', exact: true }).click();
		await expect(dialog.getByText(/more than your available balance/)).toBeVisible();
		await dialog.getByLabel('Amount in dollars').fill(amount!);
		await expect(dialog.getByRole('status')).toContainText(receives!);
	};
	const send = async () => {
		await dialog.getByRole('button', { name: 'Withdraw', exact: true }).click();
		await expect(dialog).toBeHidden();
		await expect(main(page).getByRole('term').filter({ hasText: 'Being sent to you' })).toBeVisible();
	};
	await ask();
	await inspectBoth(page, info, `withdraw-${info.project.name}`);
	await send();
	await page.getByRole('link', { name: 'See all' }).click();
	await page.waitForURL('/revenue/transactions');
	await page
		.getByRole('button', { name: `Cancel withdrawal of ${taken}` })
		.first()
		.click();
	await agree(page, 'Cancel withdrawal');
	const returned = main(page).getByRole('listitem').filter({ hasText: 'Withdrawal returned' });
	await expect(returned.filter({ hasText: `+${taken}` }).first()).toBeVisible();
	await inspectBoth(page, info, `transactions-${info.project.name}`);

	await ask();
	await send();
	await inspectBoth(page, info, `revenue-${info.project.name}`);
	await open(page, '/admin/payouts');
	const waiting = page.getByRole('article', { name: `${ADMIN}, ${taken}` }).last();
	await expect(waiting).toContainText('someone@example.com');
	await inspectBoth(page, info, `payouts-${info.project.name}`);
	const reference = `payment ${unique()}`;
	await waiting.getByRole('link', { name: 'Refuse' }).click();
	await page.getByRole('dialog').getByRole('link', { name: 'Cancel' }).click();
	await waiting.getByRole('link', { name: 'Mark as sent' }).click();
	const marking = page.getByRole('dialog', { name: `${receives} for ${ADMIN}` });
	await inspectBoth(page, info, `payout-${info.project.name}`);
	await marking.getByLabel('Payment reference').fill(reference);
	await marking.getByRole('button', { name: 'Yes, it is sent' }).click();
	await expect(marking).toBeHidden();
	await expect(page.getByRole('cell', { name: reference })).toBeVisible();

	await open(page, '/revenue/transactions');
	const sent = main(page).getByRole('listitem').filter({ hasText: reference });
	await expect(sent).toContainText('Sent');
	await expect(sent).toContainText(`-${taken}`);
	await expect(page.getByText('someone@example.com')).toHaveCount(0);
});

test('without money there is nothing to withdraw, and the queue is for administrators', async ({
	browser
}) => {
	const page = await person(browser, `poor${unique()}`, '/revenue');
	await expect(main(page).getByText('$0.00').first()).toBeVisible();
	await expect(main(page).getByRole('link', { name: /^Withdraw/ })).toHaveCount(0);
	await expect(page.getByText('Nothing earned yet')).toBeVisible();
	expect((await page.goto('/admin/payouts'))?.status()).toBe(404);
});
