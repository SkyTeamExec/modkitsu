import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import type { Card } from '#lib/server/cards.ts';
import { read } from '#lib/server/form.ts';
import { remote } from '#lib/server/images.ts';
import { listed } from '#lib/server/projects.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const [{ data, problem }, { items: offered }] = await Promise.all([
		attempt(api(event).GET('/v1/me/modrinth/projects')),
		ok(api(event).GET('/v1/auth/providers'))
	]);
	// The same cards as everywhere, with the numbers and pictures of Modrinth.
	const projects = data?.items.map(
		({ icon_url, picture_url, copied_to, ...p }): Card & { copied_to: string } => ({
			...listed({ ...p, icon: '' }),
			...{ by: undefined, visibility: undefined, followers: p.followers, copied_to },
			...{ picture: remote(icon_url, 'icon'), scene: remote(picture_url, 'cover') }
		})
	);
	return { projects, problem, offered: offered.includes('modrinth') };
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
