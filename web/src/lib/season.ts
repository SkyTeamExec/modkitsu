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
	},
	halloween: {
		name: 'Halloween',
		about: 'Violet hills, carved pumpkins, bare trees and bats.',
		drift: 'Bats',
		icon: 'pumpkin'
	},
	newyear: {
		name: 'New Year',
		about: 'Midnight blue and gold, fireworks, balloons and confetti.',
		drift: 'Confetti',
		icon: 'firework'
	},
	ramadan: {
		name: 'Ramadan',
		about: 'Ramadan and Eid al-Fitr: green and gold, a crescent, lanterns and dates.',
		drift: 'Stars',
		icon: 'crescent'
	},
	earth: {
		name: 'Earth Day',
		about: 'Fresh green and blue, a globe, seedlings and windmills.',
		drift: 'Seedlings',
		icon: 'globe'
	},
	minecraft: {
		name: 'Minecraft birthday',
		about: 'Grass green and earth brown, a cake, pickaxes and tumbling blocks.',
		drift: 'Blocks',
		icon: 'pickaxe'
	},
	anniversary: {
		name: 'ModKitsu birthday',
		about: 'Fox orange and violet, a cake, flags and balloons.',
		drift: 'Sparks',
		icon: 'cake'
	}
};

export const MONTHS = Array.from({ length: 12 }, (_, n) =>
	new Date(Date.UTC(2024, n)).toLocaleString('en', { month: 'long', timeZone: 'UTC' })
);
/** `12-01` as people write it: 1 December. */
export const dayName = (day: string) => `${Number(day.slice(3))} ${MONTHS[Number(day.slice(0, 2)) - 1]}`;
