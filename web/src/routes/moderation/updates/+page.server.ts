import { queue } from '#lib/server/queue.ts';

export async function load(event) {
	await event.parent();
	return queue(event, 'version');
}
