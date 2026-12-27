import { fail } from '@sveltejs/kit';
import { atLeast, type Role } from '#lib/content.ts';
import { api, attempt, ok, type Project, type Version } from './api.ts';
import { appeal } from './appeal.ts';
import { managed } from './projects.ts';

type Event = Parameters<typeof managed>[0];

/** What stands between a project and its visitors, for Standing.svelte. `versions` are the newest ones. */
export async function standing(event: Event, project: Project, role: Role, versions: Version[]) {
	const maintainer = atLeast(role, 'maintainer');
	const hidden = project.visibility === 'hidden';
	const reviewing = !project.approved && versions.some((v) => v.status === 'in_review');
	let decisions = undefined;
	let changes = undefined;
	if ((hidden || (!project.approved && !reviewing)) && maintainer) {
		const all = await ok(
			api(event).GET('/v1/moderation/projects/{id}/decisions', {
				params: { path: { id: project.id }, query: { limit: 100 } }
			})
		);
		// The others are about single versions, which show them.
		if (hidden)
			decisions = all.items.filter(({ decision }) => decision === 'hidden' || decision === 'restored');
		else if (all.items[0]?.decision === 'returned') changes = all.items[0].reason;
	}
	const ready =
		project.visibility === 'draft' && maintainer && versions.some((v) => v.status === 'published');
	return { decisions, changes, reviewing, ready };
}

/** The form actions behind Standing.svelte. */
export const answers = {
	appeal,
	publish: async (event: Event) => {
		const { csrf, project } = await managed(event);
		const { problem } = await attempt(
			api(event).PATCH('/v1/projects/{id}', {
				params: { header: csrf, path: { id: project.id } },
				body: { visibility: 'public' }
			})
		);
		if (problem) return fail(problem.status, { publishing: problem });
	}
};
