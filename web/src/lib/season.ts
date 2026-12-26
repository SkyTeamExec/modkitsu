import type { components } from '#lib/api/schema.d.ts';
import type { IconName } from '#lib/components/Icon.svelte';

export type Season = components['schemas']['season']['season'];

/** `drift` is what falls or floats by. */
type Look = { name: string; about: string; drift: string; icon: IconName };
export const SEASONS: Record<Exclude<Season, 'none'>, Look> = {
	snow: {
		name: 'Snow',
		about: 'White hills, Christmas trees and falling snow.',
		drift: 'Snow',
		icon: 'snow'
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
