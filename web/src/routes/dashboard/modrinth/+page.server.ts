import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const [{ data, problem }, { items: offered }] = await Promise.all([
		attempt(api(event).GET('/v1/me/modrinth/projects')),
		ok(api(event).GET('/v1/auth/providers'))
	]);
	return { projects: data?.items, problem, offered: offered.includes('modrinth') };
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { id, slug } = read(await event.request.formData(), 'id', 'slug');
		const { data, problem } = await attempt(
			api(event).POST('/v1/me/modrinth/projects/{modrinth_id}/copy', {
				params: { header: csrf, path: { modrinth_id: id } },
				body: { slug }
			})
		);
		if (problem) return fail(problem.status, { problem, id, slug });
		const { project, versions, left_out, unknown_game_versions: unknown } = data!;
		return { copied: { title: project.title, slug: project.slug, versions, left_out, unknown } };
	}
};
