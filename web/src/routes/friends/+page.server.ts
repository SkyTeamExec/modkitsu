import { fail } from '@sveltejs/kit';
import type { RequestEvent } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

/** Who an id is; one who deleted their account keeps no name. */
async function named(event: RequestEvent, id: string) {
	const { data } = await attempt(api(event).GET('/v1/users/{user}', { params: { path: { user: id } } }));
	return { name: data?.username ?? '', avatar: data?.avatar_url ?? '' };
}

export async function load(event) {
	await signedIn(event);
	const [list, blocks, settings, invite, servers] = await Promise.all([
		ok(api(event).GET('/v1/me/friends')),
		ok(api(event).GET('/v1/me/blocks')),
		ok(api(event).GET('/v1/me/friend-settings')),
		ok(api(event).GET('/v1/me/friend-invite')),
		// Only to invite somebody there; the page does without.
		attempt(api(event).GET('/v1/servers', { params: { query: {} } }))
	]);
	// shortcut: one question for each person, of at most 200; ask for many at once if the page gets slow.
	const [friends, blocked] = await Promise.all([
		Promise.all(list.items.map(async (f) => ({ ...f, ...(await named(event, f.user_id)) }))),
		Promise.all(blocks.items.map(async (b) => ({ ...b, ...(await named(event, b.user_id)) })))
	]);
	return {
		friends,
		blocked,
		requests: settings.requests,
		link: `${event.url.origin}/friends/invite/${invite.code}`,
		servers: (servers.data?.items ?? []).map((s) => ({ name: s.name, code: s.code })),
		// A world one is invited into, from the inbox.
		world: /^[A-Z0-9]{8}$/.exec(event.url.searchParams.get('world') ?? '')?.[0] ?? ''
	};
}

type Call = (
	event: RequestEvent,
	csrf: Awaited<ReturnType<typeof signedIn>>['csrf'],
	data: FormData
) => ReturnType<typeof attempt>;

/** An action that asks the API for one thing and says why it did not work. */
const act = (call: Call) => async (event: RequestEvent) => {
	const { csrf } = await signedIn(event);
	const { problem } = await call(event, csrf, await event.request.formData());
	if (problem) return fail(problem.status, { problem });
};
const who = (data: FormData) => read(data, 'id').id;

export const actions = {
	/** By user name, which is how people know each other. */
	add: async (event) => {
		const { csrf } = await signedIn(event);
		const { name } = read(await event.request.formData(), 'name');
		const found = await attempt(
			api(event).GET('/v1/users/{user}', { params: { path: { user: name.trim() } } })
		);
		if (found.problem) return fail(found.problem.status, { problem: found.problem, name });
		const { problem } = await attempt(
			api(event).PUT('/v1/me/friends/{id}', { params: { header: csrf, path: { id: found.data!.id } } })
		);
		if (problem) return fail(problem.status, { problem, name });
	},
	accept: act((event, csrf, data) =>
		attempt(api(event).PUT('/v1/me/friends/{id}', { params: { header: csrf, path: { id: who(data) } } }))
	),
	/** Also declines a request and takes one back. */
	remove: act((event, csrf, data) =>
		attempt(api(event).DELETE('/v1/me/friends/{id}', { params: { header: csrf, path: { id: who(data) } } }))
	),
	block: act((event, csrf, data) =>
		attempt(api(event).PUT('/v1/me/blocks/{id}', { params: { header: csrf, path: { id: who(data) } } }))
	),
	unblock: act((event, csrf, data) =>
		attempt(api(event).DELETE('/v1/me/blocks/{id}', { params: { header: csrf, path: { id: who(data) } } }))
	),
	privacy: act((event, csrf, data) =>
		attempt(
			api(event).PUT('/v1/me/friend-settings', {
				params: { header: csrf },
				body: { requests: read(data, 'requests').requests as 'everyone' }
			})
		)
	),
	newlink: act((event, csrf) =>
		attempt(api(event).DELETE('/v1/me/friend-invite', { params: { header: csrf } }))
	),
	nickname: act((event, csrf, data) =>
		attempt(
			api(event).PUT('/v1/me/friends/{id}/note', {
				params: { header: csrf, path: { id: who(data) } },
				body: { nickname: read(data, 'nickname').nickname }
			})
		)
	),
	invite: act((event, csrf, data) =>
		attempt(
			api(event).POST('/v1/me/friends/{id}/invite', {
				params: { header: csrf, path: { id: who(data) } },
				body: { kind: 'server', code: read(data, 'code').code }
			})
		)
	)
};
