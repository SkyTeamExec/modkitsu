import type { components } from '#lib/api/schema.d.ts';
import type { IconName } from '#lib/components/Icon.svelte';

type Kind = components['schemas']['preference']['kind'];
/** What a notification can be about. */
export const NOTICES: Record<Kind, { label: string; icon: IconName }> = {
	new_version: { label: 'New versions of projects you follow', icon: 'download' },
	comment: { label: 'Comments on your projects', icon: 'person' },
	decision: { label: 'Moderation decisions about your projects', icon: 'moderation' },
	security: { label: 'Something you downloaded turns out to be malicious', icon: 'flag' },
	revenue: { label: 'Settled revenue', icon: 'revenue' }
};
