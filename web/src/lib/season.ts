import type { components } from '#lib/api/schema.d.ts';
import type { IconName } from '#lib/components/Icon.svelte';

export type Season = components['schemas']['season']['season'];
/** When a season is on by itself: MM-DD, both days included. */
export type Period = components['schemas']['seasonPeriod'];

/** `drift` is what falls or floats by. */
type Look = { name: string; about: string; drift: string; icon: IconName };
export const SEASONS: Record<Exclude<Season, 'none'>, Look> = {
	snow: {
		name: 'Snow',
		about: 'White hills, Christmas trees and falling snow.',
		drift: 'Snow',
		icon: 'snow'
	},
	lunar: {
		name: 'Lunar',
		about: 'The Lunar New Year: red and gold, plum trees and lanterns that rise.',
		drift: 'Lanterns',
		icon: 'lantern'
	},
	spring: {
		name: 'Spring',
		about: 'Fresh green, trees in blossom and petals in the wind.',
		drift: 'Petals',
		icon: 'flower'
	},
	summer: {
		name: 'Summer',
		about: 'Warm meadows, sunflowers and fireflies.',
		drift: 'Fireflies',
		icon: 'sun'
	},
	autumn: {
		name: 'Autumn',
		about: 'Golden hills, red trees and falling leaves.',
		drift: 'Leaves',
		icon: 'leaf'
	}
};

export const MONTHS = Array.from({ length: 12 }, (_, n) =>
	new Date(Date.UTC(2024, n)).toLocaleString('en', { month: 'long', timeZone: 'UTC' })
);
/** `12-01` as people write it: 1 December. */
export const dayName = (day: string) => `${Number(day.slice(3))} ${MONTHS[Number(day.slice(0, 2)) - 1]}`;
