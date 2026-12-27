// The pages of web/ ask with fetch. What is meant for ModKitsu goes through Rust, which has the session.
import { api } from '../api.ts';
import { app } from '../state.svelte.ts';
import { post } from './pages.svelte.ts';

const real = window.fetch.bind(window);

/** Pictures of people and skins come as a path on the site. No text can hold this: its quotes are escaped. */
export const whole = (json: string, site: string) =>
	json.replace(/"(avatar_url|url)":"(?=\/v1\/)/g, `"$1":"${site}`);

window.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
	// An action of the open page, from lib/upload.ts.
	if (typeof input === 'string' && input.startsWith('?/'))
		return Response.json(await post(input, init?.body as FormData));
	const request = new Request(input, init);
	const url = new URL(request.url);
	const ours = url.origin === location.origin || url.origin === app.site;
	if (!ours || !url.pathname.startsWith('/v1/')) return real(input, init);
	if (/\/(skins|avatar)\//.test(url.pathname)) return new Response(await api.skinPicture({ url: url.href }));
	const { status, body } = await api.ask({
		of: {
			method: request.method,
			path: decodeURI(url.pathname.slice('/v1/'.length)),
			query: url.search.slice(1),
			kind: request.headers.get('content-type') ?? '',
			body: [...new Uint8Array(await request.arrayBuffer())]
		}
	});
	return new Response(status === 204 ? null : whole(body, app.site), {
		status,
		headers: { 'content-type': 'application/json' }
	});
}) as typeof fetch;
