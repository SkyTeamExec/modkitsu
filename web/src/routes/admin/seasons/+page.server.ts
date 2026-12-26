import { fail } from '@sveltejs/kit';
import type { Season } from '#lib/season.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { season } from '#lib/server/season.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
}

export const actions = {
	default: async (event) => {
		const { csrf } = await admin(event);
		const chosen = read(await event.request.formData(), 'season').season as Season;
		const { problem } = await attempt(
			api(event).PUT('/v1/season', { params: { header: csrf }, body: { season: chosen } })
		);
		season.forget();
		if (problem) return fail(problem.status, { problem });
	}
};
