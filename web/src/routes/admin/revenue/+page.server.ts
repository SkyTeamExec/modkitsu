import { fail, redirect } from '@sveltejs/kit';
import { parseDecimal } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const [rates, settlements] = await Promise.all([
		ok(api(event).GET('/v1/admin/revenue/rates')),
		ok(api(event).GET('/v1/admin/revenue/settlements'))
	]);
	const month = (from: number) => {
		const now = new Date();
		return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + from)).toISOString().slice(0, 7);
	};
	const over = month(-1);
	const settled = settlements.items.filter((s) => !s.reversal_id);
	const last = settled.map((s) => s.period).sort();
	return {
		coming: month(1),
		over,
		/** The rate of this month: the last one that has begun. */
		rate: rates.items.filter((r) => r.period <= month(0)).sort((a, b) => b.period.localeCompare(a.period))[0],
		last: last.at(-1),
		waits: !!last.length && last.at(-1)! < over,
		net: settled.reduce((sum, s) => sum + s.net_micros, 0),
		creators: settled.reduce((sum, s) => sum + share(s), 0),
		asked: event.url.searchParams.get('do'),
		rates: rates.items.map((r) => ({ ...r, id: r.period })),
		settlements: settlements.items.map((s) => ({ ...s, id: s.transaction_id, share: share(s) }))
	};
}

/** What the creators of a month get together. */
const share = (s: { net_micros: number; creator_bps: number }) =>
	Math.floor((s.net_micros * s.creator_bps) / 10_000);

const invalid = (code: string, detail: string) => ({ status: 422, code, detail });

export const actions = {
	rate: async (event) => {
		const { csrf } = await admin(event);
		const values = read(await event.request.formData(), 'period', 'percent');
		// Two decimals of a percent are basis points.
		const creator_bps = parseDecimal(values.percent, 2);
		if (creator_bps === undefined)
			return fail(422, {
				rate: { values, problem: invalid('invalid_rate', 'Write a number such as 80 or 82.5.') }
			});
		const { problem } = await attempt(
			api(event).POST('/v1/admin/revenue/rates', {
				params: { header: csrf },
				body: { period: values.period, creator_bps }
			})
		);
		if (problem) return fail(problem.status, { rate: { values, problem } });
		redirect(303, '/admin/revenue');
	},
	settle: async (event) => {
		const { csrf } = await admin(event);
		const values = read(await event.request.formData(), 'period', 'amount');
		const net_micros = parseDecimal(values.amount, 6);
		if (!net_micros)
			return fail(422, {
				settle: { values, problem: invalid('invalid_amount', 'Write an amount in dollars such as 1234.56.') }
			});
		const { problem } = await attempt(
			api(event).POST('/v1/admin/revenue/settlements', {
				params: { header: csrf },
				body: { period: values.period, net_micros }
			})
		);
		if (problem) return fail(problem.status, { settle: { values, problem } });
		redirect(303, '/admin/revenue');
	},
	reverse: async (event) => {
		const { csrf } = await admin(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).POST('/v1/admin/revenue/transactions/{id}/reversal', {
				params: { header: csrf, path: { id } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
