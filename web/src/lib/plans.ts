type Priced = {
	price_cents: number;
	year_price_cents: number;
	period_months: number;
	sale_cents: number;
	sale_year_cents: number;
};

/** What a plan costs today, asked for by the year or not. */
export function offer(p: Priced, byYear: boolean) {
	const yearly = byYear && p.year_price_cents > 0;
	const months = yearly ? 12 : p.period_months;
	// What a year saves over paying month by month, the discount being on both.
	const saved = yearly
		? Math.round((1 - p.sale_year_cents / ((p.sale_cents * 12) / p.period_months)) * 100)
		: 0;
	return {
		yearly,
		cents: yearly ? p.sale_year_cents : p.sale_cents,
		before: yearly ? p.year_price_cents : p.price_cents,
		months,
		saved: Math.max(0, saved || 0)
	};
}
