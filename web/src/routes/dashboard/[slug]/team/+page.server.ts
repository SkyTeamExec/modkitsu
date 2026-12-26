import { error, fail } from '@sveltejs/kit';
import { atLeast, ROLES, type Role } from '#lib/content.ts';
import { api, attempt, ok, type Member } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { named, people } from '#lib/server/names.ts';
import { managed } from '#lib/server/projects.ts';
import type { RequestEvent } from './$types';

export async function load(event) {
	const { project, role } = await event.parent();
	if (role !== 'owner') error(404, 'Not found');
	const { items } = await ok(
		api(event).GET('/v1/projects/{id}/members', { params: { path: { id: project.id } } })
	);
	const [names, mine] = await Promise.all([
		people(
			event,
			items.map((m) => m.user_id)
		),
		ok(api(event).GET('/v1/me/organizations'))
	]);
	return {
		/** Those this person may bring the project into. */
		organizations: mine.items
			.filter((o) => o.accepted && atLeast(o.role, 'maintainer'))
			.map(({ id, name }) => ({ value: id, label: name })),
		members: items.map((m) => ({
			...m,
			id: m.user_id,
			name: named(names, m.user_id, (u) => u.username, 'Deleted account')
		}))
	};
}

/** Catalog replaces the whole team at once, so that the shares always add up. */
async function save(event: RequestEvent, change: (members: Member[]) => Member[]) {
	const { csrf, project } = await managed(event);
	const params = { path: { id: project.id } };
	const now = await attempt(api(event).GET('/v1/projects/{id}/members', { params }));
	if (now.problem) return now;
	return attempt(
		api(event).PUT('/v1/projects/{id}/members', {
			params: { ...params, header: csrf },
			body: { members: change(now.data!.items) }
		})
	);
}

export const actions = {
	add: async (event) => {
		const values = read(await event.request.formData(), 'username', 'role');
		const { data: person, problem: unknown } = await attempt(
			api(event).GET('/v1/users/{user}', { params: { path: { user: values.username || '-' } } })
		);
		if (unknown?.status === 404)
			return fail(404, {
				add: { values, problem: { code: 'no_user', detail: 'Nobody here has that user name.' } }
			});
		if (unknown) return fail(unknown.status, { add: { values, problem: unknown } });
		const role = (values.role in ROLES ? values.role : 'viewer') as Role;
		let known = false;
		const { problem } = await save(event, (members) => {
			known = members.some((m) => m.user_id === person!.id);
			return known ? members : [...members, { user_id: person!.id, role, share_bps: 0 }];
		});
		if (known)
			return fail(409, {
				add: { values, problem: { code: 'no_user', detail: 'That person is already in the team.' } }
			});
		if (problem) return fail(problem.status, { add: { values, problem } });
	},
	save: async (event) => {
		const form = await event.request.formData();
		const { problem } = await save(event, (members) =>
			members.map((m) => {
				const values = read(form, `role-${m.user_id}`, `share-${m.user_id}`);
				const role = values[`role-${m.user_id}`]!;
				return {
					user_id: m.user_id,
					// Somebody added meanwhile is not in the form and stays as they are.
					role: role in ROLES ? (role as Role) : m.role,
					share_bps: role ? Math.round(Number(values[`share-${m.user_id}`]) * 100) : m.share_bps
				};
			})
		);
		if (problem) return fail(problem.status, { problem });
	},
	join: async (event) => {
		const { csrf, project } = await managed(event);
		const { organization } = read(await event.request.formData(), 'organization');
		const { problem } = await attempt(
			api(event).PUT('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: organization, project_id: project.id } }
			})
		);
		if (problem) return fail(problem.status, { organization: problem });
	},
	part: async (event) => {
		const { csrf, project } = await managed(event);
		if (!project.organization) return;
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: project.organization.id, project_id: project.id } }
			})
		);
		if (problem) return fail(problem.status, { organization: problem });
	},
	remove: async (event) => {
		const { csrf, project } = await managed(event);
		const { user } = read(await event.request.formData(), 'user');
		const { problem } = await attempt(
			api(event).DELETE('/v1/projects/{id}/members/{user_id}', {
				params: { header: csrf, path: { id: project.id, user_id: user } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
