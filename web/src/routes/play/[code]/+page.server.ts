import { api, ok } from '#lib/server/api.ts';
import { picture, remote } from '#lib/server/images.ts';
import { me } from '#lib/server/session.ts';

export async function load(event) {
	const params = { path: { code: event.params.code } };
	const [session, page] = await Promise.all([me(event), ok(api(event).GET('/v1/play/{code}', { params }))]);
	const user = session && !('mfa_required' in session) ? session : null;
	const { data: owner } = await api(event).GET('/v1/users/{user}', {
		params: { path: { user: page.owner_id } }
	});
	return {
		server: page,
		topic: `server.${page.id}`,
		signedIn: !!user,
		admin: user?.role === 'admin',
		csrf: user?.csrf_token ?? '',
		owner: owner ? { username: owner.username, avatar_url: owner.avatar_url } : null,
		// The machine of the server reads its files first, so the rest of the page does not wait.
		mods: api(event)
			.GET('/v1/play/{code}/mods', { params })
			.then(({ data }) =>
				data
					? data.items.map((m) => ({
							...m,
							picture: m.icon ? (m.source === 'modkitsu' ? picture : remote)(m.icon, 'icon') : null
						}))
					: null
			)
			.catch(() => null)
	};
}
