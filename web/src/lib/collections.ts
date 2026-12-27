import type { IconName } from '#lib/components/Icon.svelte';

/** Who can see a collection. */
export const SEEN = {
	private: { label: 'Private', icon: 'lock', about: 'Only you can see it.' },
	unlisted: { label: 'Unlisted', icon: 'link', about: 'Everybody with the link can see it.' },
	public: { label: 'Public', icon: 'globe', about: 'Everybody can see it, also on your profile.' }
} as const satisfies Record<string, { label: string; icon: IconName; about: string }>;
export type Seen = keyof typeof SEEN;

export const projectCount = (n: number) => (n === 1 ? '1 project' : `${n} projects`);
