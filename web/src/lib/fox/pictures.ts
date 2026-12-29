import type { Season } from '#lib/season.ts';
import type { Clip, Still } from './clips.ts';

const files = import.meta.glob<string>('./pictures/*/*.webp', {
	eager: true,
	query: '?url',
	import: 'default'
});
/** shortcut: summer has no pictures of its own; delete this when dev/mascot.ts has a model for it. */
const wardrobe = (season: Season) => (season === 'summer' ? 'none' : season);

export const picture = (name: Clip | Still, season: Season) =>
	files[`./pictures/${wardrobe(season)}/${name}.webp`]!;

const kept = new Map<string, Promise<unknown>>();
/** So that a movement begins with its picture and not with a gap. */
export function fetched(src: string): Promise<unknown> {
	let ready = kept.get(src);
	if (!ready) {
		const image = new Image();
		image.src = src;
		// Whoever is offline sees it stand still, and it is tried again.
		kept.set(src, (ready = image.decode().catch(() => kept.delete(src))));
	}
	return ready;
}
