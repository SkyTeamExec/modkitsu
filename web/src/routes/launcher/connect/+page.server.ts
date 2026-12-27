import { error, fail } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { signedIn } from '#lib/server/session.ts';

/** Where the launcher waits: always this computer, whatever the link says. */
function waiting(url: URL) {
	const [port, state, challenge] = ['port', 'state', 'challenge'].map((n) => url.searchParams.get(n) ?? '');
	const good = /^\d{4,5}$/.test(port!) && Number(port) >= 1024 && Number(port) <= 65535;
	if (!good || !/^[\w-]{16,128}$/.test(state!) || !/^[\w-]{43}$/.test(challenge!))
		error(400, 'This link is not whole. Start again in the launcher.');
	const back = new URL(`http://127.0.0.1:${port}/`);
	back.searchParams.set('state', state!);
	return { back, challenge: challenge!, site: url.searchParams.get('site') === '1' };
}

export async function load(event) {
	const { back, site } = waiting(event.url);
	const { username, display_name, avatar_url } = await signedIn(event);
	return { person: { username, name: display_name || username, avatar_url }, site, cancel: back.href };
}

export const actions = {
	default: async (event) => {
		const { back, challenge, site } = waiting(event.url);
		const { csrf } = await signedIn(event);
		const { data, problem } = await attempt(
			api(event).POST('/v1/auth/launcher', { params: { header: csrf }, body: { challenge, site } })
		);
		if (problem) return fail(problem.status, { problem });
		back.searchParams.set('code', data!.code);
		// Not a redirect: the security policy lets forms lead only to this site.
		return { go: back.href };
	}
};
