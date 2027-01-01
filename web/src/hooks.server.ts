import { IMAGES_URL, UPLOADS_URL } from '$app/env/private';
import type { Handle } from '@sveltejs/kit/hooks';
import { SESSION_COOKIE } from '#lib/server/api.ts';
import { unstyled } from '#lib/server/styles.ts';

export const handle: Handle = async ({ event, resolve }) => {
	const chosen = event.cookies.get('theme');
	const theme = chosen === 'light' || chosen === 'dark' ? chosen : '';
	const width = event.cookies.get('nav');
	const nav = width === 'small' || width === 'wide' ? width : '';
	const response = await resolve(event, {
		// In the first bytes, so that no page flashes in the other theme or moves its sidebar.
		transformPageChunk: ({ html }) =>
			unstyled(html)
				.replace('%theme%', theme)
				.replace('%nav%', nav)
				.replace('%scheme%', theme || 'light dark'),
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
	// Not plain same-origin, which cuts the small PayPal window off: it could not close itself.
	headers.set('cross-origin-opener-policy', 'same-origin-allow-popups');
	// A page made for one person must not stay in a cache.
	if (theme || nav || event.cookies.get(SESSION_COOKIE)) headers.set('cache-control', 'private, no-store');
	return response;
};
