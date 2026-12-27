import { error, redirect } from '@sveltejs/kit';
import { picture } from '#lib/server/images.ts';

/** The launcher knows only the hash of an icon; the address of a picture has to be signed here. */
export function GET({ params, setHeaders }) {
	if (!/^[0-9a-f]{128}$/.test(params.sha512)) error(404, 'Not found');
	setHeaders({ 'cache-control': 'public, max-age=86400' });
	redirect(302, picture(params.sha512, 'logo')!.webp, { external: true });
}
