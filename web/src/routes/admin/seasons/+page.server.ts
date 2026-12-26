import { error, fail } from '@sveltejs/kit';
import type { RequestEvent } from './$types';
import type { components } from '#lib/api/schema.d.ts';
import { SEASONS, type Period, type Season } from '#lib/season.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { season } from '#lib/server/season.ts';
import { admin } from '#lib/server/session.ts';

type Plan = components['schemas']['season'];

export async function load(event) {
	await admin(event);
	// As it is now, not as it was half a minute ago.
	season.forget();
	const { data: plan } = await attempt(api(event).GET('/v1/season'));
	if (!plan) error(503, 'Not available');
	return { plan };
}

async function change(event: RequestEvent, body: Partial<Omit<Plan, 'season'>>) {
	const { csrf } = await admin(event);
	const { problem } = await attempt(api(event).PATCH('/v1/season', { params: { header: csrf }, body }));
	season.forget();
	// The dates go back into the form.
	if (problem) return fail(problem.status, { problem, periods: body.periods });
}

export const actions = {
	choose: async (event) =>
		change(event, { chosen: read(await event.request.formData(), 'season').season as Season }),
	schedule: async (event) =>
		change(event, { scheduled: read(await event.request.formData(), 'on').on === 'yes' }),
	dates: async (event) => {
		const form = await event.request.formData();
		const day = (season: string, end: string) => {
			const { month, day } = Object.fromEntries(
				['month', 'day'].map((part) => [part, String(form.get(`${season}-${end}-${part}`) ?? '')])
			);
			return month && `${month}-${day!.padStart(2, '0')}`;
		};
		const periods = Object.keys(SEASONS)
			.map((id) => ({ season: id, starts: day(id, 'starts'), ends: day(id, 'ends') }) as Period)
			// Without months it never comes by itself.
			.filter(({ starts, ends }) => starts || ends);
		return change(event, { periods });
	}
};
