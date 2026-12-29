import type { Season } from '#lib/season.ts';
import type { Clip, Still } from './clips.ts';

const files = import.meta.glob<string>('./pictures/*/*.webp', {
	eager: true,
	query: '?url',
	import: 'default'
});
/** shortcut: no models for these yet, they borrow; delete an entry when dev/mascot.ts draws its own. */
const borrowed: Partial<Record<Season, Season>> = {
	halloween: 'autumn',
	newyear: 'snow',
	ramadan: 'none',
	earth: 'spring',
	minecraft: 'none',
	anniversary: 'none'
};

export const picture = (name: Clip | Still, season: Season) =>
	files[`./pictures/${borrowed[season] ?? season}/${name}.webp`]!;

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
