import { fail, redirect } from '@sveltejs/kit';
import { parseDecimal } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { named, people } from '#lib/server/names.ts';
import { admin } from '#lib/server/session.ts';
import type { Method } from '#lib/payouts.ts';

export async function load(event) {
	await admin(event);
	const [open, past, methods] = await Promise.all([
		ok(api(event).GET('/v1/admin/revenue/payouts')),
		ok(api(event).GET('/v1/admin/revenue/payouts', { params: { query: { status: 'decided' } } })),
		ok(api(event).GET('/v1/admin/revenue/methods'))
	]);
	const names = await people(
		event,
		[...open.items, ...past.items].map((p) => p.user_id)
	);
	const who = <T extends { user_id: string }>(p: T) => ({
		...p,
		who: named(names, p.user_id, (u) => u.username, 'Deleted account')
	});
	// Without scripts a link opens a dialog: ?send=, ?refuse= or ?method= with what it is about.
	const [what = '', id = ''] = [...event.url.searchParams][0] ?? [];
	return {
		...{ open: open.items.map(who), past: past.items.map(who), methods: methods.items },
		asked: { what, id }
	};
}

export const actions = {
	decide: async (event) => {
		const { csrf } = await admin(event);
		const { id, decision, note } = read(await event.request.formData(), 'id', 'decision', 'note');
		const { problem } = await attempt(
			api(event).POST('/v1/admin/revenue/payouts/{id}/decision', {
				params: { header: csrf, path: { id } },
				body: { decision: decision as 'paid' | 'rejected', note }
			})
		);
		if (problem) return fail(problem.status, { decide: { id, decision, note, problem } });
		redirect(303, '/admin/payouts');
	},
	method: async (event) => {
		const { csrf } = await admin(event);
		const values = read(
			await event.request.formData(),
			...(['id', 'enabled', 'percent', 'lowest', 'minimum'] as const)
		);
		const id = values.id as Method['id'];
		const fee_bps = parseDecimal(values.percent, 2);
		const min_fee_micros = parseDecimal(values.lowest, 6);
		const minimum_micros = parseDecimal(values.minimum, 6);
		if (fee_bps === undefined || min_fee_micros === undefined || !minimum_micros) {
			const detail = 'Write numbers such as 3.84 for the fee and 0.25 for an amount in dollars.';
			return fail(422, { method: { id, values, problem: { code: 'invalid_method', detail } } });
		}
		const { problem } = await attempt(
			api(event).PUT('/v1/admin/revenue/methods/{id}', {
				params: { header: csrf, path: { id } },
				body: { enabled: values.enabled === 'on', fee_bps, min_fee_micros, minimum_micros }
			})
		);
		if (problem) return fail(problem.status, { method: { id, values, problem } });
		redirect(303, '/admin/payouts');
	}
};
