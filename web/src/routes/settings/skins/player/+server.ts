import { error } from '@sveltejs/kit';
import { signedIn } from '#lib/server/session.ts';
import { playerSkin } from '#lib/server/mojang.ts';

// The browser may not ask Mojang itself, which lets no other site read its answers.
export async function GET(event) {
	await signedIn(event);
	const found = await playerSkin(event.url.searchParams.get('name') ?? '', event.fetch).catch((cause) => {
		console.warn('mojang', cause);
		error(502, 'Mojang does not answer right now. Try again soon.');
	});
	if ('problem' in found) error(404, found.problem);
	return new Response(found.png, {
		headers: {
			'content-type': 'image/png',
			'x-skin-name': found.name,
			'x-skin-slim': String(found.slim),
			'cache-control': 'private, max-age=60'
		}
	});
}
