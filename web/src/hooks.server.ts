import { IMAGES_URL, UPLOADS_URL } from '$app/env/private';
import type { Handle } from '@sveltejs/kit/hooks';
import { SESSION_COOKIE } from '#lib/server/api.ts';

export const handle: Handle = async ({ event, resolve }) => {
	const response = await resolve(event, {
		// The rest of the font files load only for the alphabets a page uses.
		preload: ({ type, path }) =>
			type === 'js' || type === 'css' || (type === 'font' && path.includes('host-grotesk-latin-wght-normal'))
	});
	const { headers } = response;
	const csp = headers.get('content-security-policy');
	if (csp)
		headers.set(
			'content-security-policy',
			csp
				.replace("img-src 'self'", `img-src 'self' ${new URL(IMAGES_URL).origin}`)
				.replace("connect-src 'self'", `connect-src 'self' ${new URL(UPLOADS_URL).origin}`)
		);
	headers.set('x-content-type-options', 'nosniff');
	headers.set('referrer-policy', 'strict-origin-when-cross-origin');
	headers.set('cross-origin-opener-policy', 'same-origin');
	// A page made for a signed-in person must not stay in a cache.
	if (event.cookies.get(SESSION_COOKIE)) headers.set('cache-control', 'private, no-store');
	return response;
};
