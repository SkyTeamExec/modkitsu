import { error, fail, redirect } from '@sveltejs/kit';
import { atLeast, ROLES, type Role } from '#lib/content.ts';
import type { components } from '#lib/api/schema.d.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { named, people } from '#lib/server/names.ts';
import { managedOrganization } from '#lib/server/organizations.ts';
import { signedIn } from '#lib/server/session.ts';
import type { RequestEvent } from './$types';

type Member = components['schemas']['organizationMember'];

export async function load(event) {
	const { organization: found, role } = await event.parent();
	if (role !== 'owner') error(404, 'Not found');
	const names = await people(
		event,
		found.members.map((m) => m.user_id)
	);
	return {
		members: found.members.map((m) => ({
			...{ id: m.user_id, role: m.role, accepted: m.accepted },
			name: named(names, m.user_id, (u) => u.username, 'Deleted account'),
			avatar_url: names[m.user_id]?.avatar_url
		})),
		asked: event.url.searchParams.get('role') ?? '',
		inviting: event.url.searchParams.get('do') === 'invite'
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
	role: async (event) => {
		const { user, role } = read(await event.request.formData(), 'user', 'role');
		const { problem } = await save(event, (members) =>
			members.map((m) => (m.user_id === user ? { ...m, role: roleOf(role) } : m))
		);
		if (problem) return fail(problem.status, { role: { problem, user } });
		// Whoever gives up owning it cannot open this page any more.
		if (user === (await signedIn(event)).id && roleOf(role) !== 'owner')
			redirect(
				303,
				atLeast(roleOf(role), 'maintainer')
					? `/organizations/${event.params.slug}/settings`
					: '/organizations'
			);
	},
	remove: async (event) => {
		const { csrf, organization, id } = await managedOrganization(event);
		const { user } = read(await event.request.formData(), 'user');
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/members/{user_id}', {
				params: { header: csrf, path: { id: organization.id, user_id: user } }
			})
		);
		if (problem) return fail(problem.status, { remove: problem });
		if (user === id) redirect(303, '/organizations');
	}
};
