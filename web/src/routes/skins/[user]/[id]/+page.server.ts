import { error } from '@sveltejs/kit';
import { actions as mine } from '../../../settings/skins/+page.server.ts';
import type { Actions } from './$types';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export function load({ params, url }) {
	if (!UUID.test(params.user) || !UUID.test(params.id)) error(404, 'Not found');
	// The name travels in the link; it is only ever shown as text, and identity checks it when it is kept.
	return {
		picture: `/v1/users/${params.user}/skins/${params.id}`,
		name: url.searchParams.get('name')?.trim().slice(0, 64) || 'A skin'
	};
}

/** Keeping it is the same as keeping one's own. */
// Only the address differs, which the action does not read.
export const actions = { add: mine.add } as unknown as Actions;
