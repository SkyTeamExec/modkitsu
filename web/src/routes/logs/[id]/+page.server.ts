import { error, fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { isStaff, me, signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { id } = event.params;
	if (!/^[0-9a-f-]{36}$/i.test(id)) error(404, 'Not found');
	const [log, viewer] = await Promise.all([
		ok(api(event).GET('/v1/logs/{id}', { params: { path: { id } } })),
		me(event)
	]);
	const known = viewer && 'id' in viewer ? viewer : null;
	return { log, removes: log.mine || (!!known && isStaff(known.role)) };
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { problem } = await attempt(
			api(event).DELETE('/v1/logs/{id}', { params: { header: csrf, path: { id: event.params.id } } })
		);
		if (problem) return fail(problem.status, { problem });
		redirect(303, '/library/logs');
	}
};
