import { fail, redirect } from '@sveltejs/kit';
import { ROLES, type Role } from '#lib/content.ts';
import type { components } from '#lib/api/schema.d.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { picture } from '#lib/server/images.ts';
import { named, people } from '#lib/server/names.ts';
import { managedOrganization } from '#lib/server/organizations.ts';
import { complete } from '#lib/server/upload.ts';
import type { RequestEvent } from './$types';

type Member = components['schemas']['organizationMember'];

export async function load(event) {
	const { organization: found, role, moderates } = await managedOrganization(event);
	const [names, inside, mine] = await Promise.all([
		people(
			event,
			found.members.map((m) => m.user_id)
		),
		// shortcut: the newest 100 public projects, add pages when an organization has more.
		ok(api(event).GET('/v1/projects', { params: { query: { organization: found.id, limit: 100 } } })),
		// Also drafts, which the public list leaves out.
		role ? ok(api(event).GET('/v1/me/projects', { params: { query: { limit: 100 } } })) : { items: [] }
	]);
	const own = mine.items.filter((p) => p.organization?.id === found.id);
	const projects = [...own, ...inside.items.filter((p) => !own.some((o) => o.id === p.id))];
	return {
		organization: { slug: found.slug, name: found.name, summary: found.summary, sha512: found.icon },
		icon: picture(found.icon, 'logo'),
		role,
		moderates,
		members: found.members.map((m) => ({
			...m,
			id: m.user_id,
			name: named(names, m.user_id, (u) => u.username, 'Deleted account')
		})),
		projects: projects.map(({ id, slug, title, type, icon }) => ({
			...{ id, slug, title, type },
			icon: picture(icon, 'icon')
		})),
		/** Those that could come in. Whether this person owns them, catalog checks. */
		free: mine.items.filter((p) => !p.organization).map(({ id, title }) => ({ value: id, label: title }))
	};
}

/** Catalog replaces the whole list at once. */
async function save(event: RequestEvent, change: (members: Member[]) => Member[]) {
	const { csrf, organization } = await managedOrganization(event);
	return attempt(
		api(event).PUT('/v1/organizations/{id}/members', {
			params: { header: csrf, path: { id: organization.id } },
			body: { members: change(organization.members).map(({ user_id, role }) => ({ user_id, role })) }
		})
	);
}
const roleOf = (value: string): Role => (value in ROLES ? (value as Role) : 'viewer');

export const actions = {
	details: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const values = read(await event.request.formData(), 'name', 'summary');
		const { problem } = await attempt(
			api(event).PATCH('/v1/organizations/{id}', {
				params: { header: csrf, path: { id: organization.id } },
				body: values
			})
		);
		if (problem) return fail(problem.status, { details: { problem, values } });
	},
	begin: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { filename, size } = read(await event.request.formData(), 'filename', 'size');
		const { data, problem } = await attempt(
			api(event).POST('/v1/organizations/{id}/uploads', {
				params: { header: csrf, path: { id: organization.id } },
				body: { filename, size_bytes: Number(size) }
			})
		);
		if (problem) return fail(problem.status, { problem });
		return { id: data!.id, url: data!.url };
	},
	complete,
	invite: async (event) => {
		const values = read(await event.request.formData(), 'username', 'role');
		const { data: person, problem: unknown } = await attempt(
			api(event).GET('/v1/users/{user}', { params: { path: { user: values.username || '-' } } })
		);
		const refuse = (status: number, code: string, detail: string) =>
			fail(status, { invite: { values, problem: { code, detail } } });
		if (unknown?.status === 404)
			return refuse(404, 'no_user', `There is nobody called "${values.username}".`);
		if (unknown) return refuse(unknown.status, unknown.code, unknown.detail);
		let known = false;
		const { problem } = await save(event, (members) => {
			known = members.some((m) => m.user_id === person!.id);
			return known
				? members
				: [...members, { user_id: person!.id, role: roleOf(values.role), accepted: false }];
		});
		if (known) return refuse(409, 'no_user', 'That person is already in the organization.');
		if (problem) return refuse(problem.status, problem.code, problem.detail);
	},
	roles: async (event) => {
		const form = await event.request.formData();
		const { problem } = await save(event, (members) =>
			// Somebody added meanwhile is not in the form and stays as they are.
			members.map((m) => {
				const role = form.get(`role-${m.user_id}`);
				return role === null ? m : { ...m, role: roleOf(String(role)) };
			})
		);
		if (problem) return fail(problem.status, { members: problem });
	},
	remove: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { user } = read(await event.request.formData(), 'user');
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/members/{user_id}', {
				params: { header: csrf, path: { id: organization.id, user_id: user } }
			})
		);
		if (problem) return fail(problem.status, { members: problem });
	},
	bring: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).PUT('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: organization.id, project_id: project } }
			})
		);
		if (problem) return fail(problem.status, { projects: problem });
	},
	take: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: organization.id, project_id: project } }
			})
		);
		if (problem) return fail(problem.status, { projects: problem });
	},
	dissolve: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}', {
				params: { header: csrf, path: { id: organization.id } }
			})
		);
		if (problem) return fail(problem.status, { dissolve: problem });
		redirect(303, '/organizations');
	}
};
