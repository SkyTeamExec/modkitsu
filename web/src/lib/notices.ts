import type { components } from '#lib/api/schema.d.ts';
import type { IconName } from '#lib/components/Icon.svelte';

type Kind = components['schemas']['preference']['kind'];
/** What a notification can be about. */
export const NOTICES: Record<Kind, { label: string; short: string; icon: IconName }> = {
	new_version: { label: 'New versions of projects you follow', short: 'New version', icon: 'download' },
	comment: { label: 'Comments on your projects', short: 'Comment', icon: 'person' },
	decision: { label: 'Moderation decisions about your projects', short: 'Moderation', icon: 'moderation' },
	security: { label: 'Something you downloaded turns out to be malicious', short: 'Security', icon: 'flag' },
	revenue: { label: 'Settled revenue', short: 'Revenue', icon: 'revenue' },
	server: {
		label: 'Your servers: crashes, installs, nodes that go offline and a plan that ends',
		short: 'Server',
		icon: 'server'
	},
	friend: { label: 'Friend requests and invitations to play', short: 'Friend', icon: 'people' }
};
