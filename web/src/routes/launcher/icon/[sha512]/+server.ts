import { error, redirect } from '@sveltejs/kit';
import { picture } from '#lib/server/images.ts';

/** The launcher knows only the hash of a picture; the address of a picture has to be signed here. */
const sizes = ['icon', 'logo', 'cover', 'full'] as const;

export function GET({ params, url, setHeaders }) {
	if (!/^[0-9a-f]{128}$/.test(params.sha512)) error(404, 'Not found');
	setHeaders({ 'cache-control': 'public, max-age=86400' });
	const size = sizes.find((s) => s === url.searchParams.get('size')) ?? 'logo';
	redirect(302, picture(params.sha512, size)!.webp, { external: true });
}
