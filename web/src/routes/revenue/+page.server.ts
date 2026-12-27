import { fail, redirect } from '@sveltejs/kit';
import { parseDecimal } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { cancel } from '#lib/server/revenue.ts';
import { signedIn } from '#lib/server/session.ts';
import type { Method } from '#lib/payouts.ts';

export async function load(event) {
	const { mfa_passed } = await signedIn(event);
	const revenue = await ok(api(event).GET('/v1/me/revenue'));
	const { searchParams } = event.url;
	return {
		available: revenue.available_micros,
		pending: revenue.pending,
		processing: revenue.processing_micros,
		total: revenue.balance_micros + revenue.processing_micros,
		methods: revenue.methods,
		items: revenue.items,
		older: !!revenue.next_cursor,
		verified: !!mfa_passed,
		// Sending the same form twice asks once.
		request: crypto.randomUUID(),
		// Without JavaScript the form is part of the page.
		asking: searchParams.has('withdraw') || searchParams.has('/withdraw')
	};
}

export const actions = {
	withdraw: async (event) => {
		const { csrf } = await signedIn(event);
		const values = read(
			await event.request.formData(),
			...(['id', 'method', 'amount', 'destination', 'country'] as const)
		);
		const amount_micros = parseDecimal(values.amount.replace(/^\$/, ''), 6);
		if (!amount_micros) {
			const problem = { code: 'invalid_amount', detail: 'Write an amount in dollars such as 12.50.' };
			return fail(422, { withdraw: { values, problem } });
		}
		const { id, destination, country } = values;
		const { problem } = await attempt(
			api(event).POST('/v1/me/payouts', {
				params: { header: csrf },
				body: { id, method: values.method as Method['id'], amount_micros, destination, country }
			})
		);
		if (problem) return fail(problem.status, { withdraw: { values, problem } });
		redirect(303, '/revenue');
	},
	cancel
};
