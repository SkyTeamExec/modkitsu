import { expect, test } from 'bun:test';
import { offer } from './plans.ts';

const plan = {
	price_cents: 1000,
	year_price_cents: 9000,
	period_months: 1,
	sale_cents: 750,
	sale_year_cents: 6750
};

test('what a plan costs by the month or by the year, and what is saved', () => {
	expect(offer(plan, false)).toEqual({ yearly: false, cents: 750, before: 1000, months: 1, saved: 0 });
	expect(offer(plan, true)).toEqual({ yearly: true, cents: 6750, before: 9000, months: 12, saved: 25 });
	// Not sold by the year: it stays as it is.
	expect(offer({ ...plan, year_price_cents: 0 }, true).months).toBe(1);
});
