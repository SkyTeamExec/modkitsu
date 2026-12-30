import { building } from '$app/env';
import { defineEnvVars } from '@sveltejs/kit/env';

// The build evaluates these too, without an environment.
const url = (value: string | undefined) => (building ? '' : new URL(value ?? '').href.replace(/\/$/, ''));

function hex(value: string | undefined): Buffer {
	if (building) return Buffer.alloc(0);
	if (!value || !/^([0-9a-f]{2}){16,}$/i.test(value)) throw new Error('must be at least 16 bytes in hex');
	return Buffer.from(value, 'hex');
}

// ORIGIN, PORT and ADDRESS_HEADER belong to adapter-node.
export const variables = defineEnvVars({
	IDENTITY_URL: { schema: url, description: 'identity service, reached inside the cluster' },
	CATALOG_URL: { schema: url, description: 'catalog service' },
	SEARCH_URL: { schema: url, description: 'search service' },
	FILE_URL: { schema: url, description: 'file service' },
	MODERATION_URL: { schema: url, description: 'moderation service' },
	COMMUNITY_URL: { schema: url, description: 'community service' },
	NOTIFICATION_URL: { schema: url, description: 'notification service' },
	ANALYTICS_URL: { schema: url, description: 'analytics service' },
	REVENUE_URL: { schema: url, description: 'revenue service' },
	FLEET_URL: { schema: url, description: 'fleet service' },
	INGEST_TOKEN: {
		schema: (value: string | undefined) => {
			if (!building && (value?.length ?? 0) < 24) throw new Error('must be at least 24 characters');
			return value ?? '';
		},
		description: 'shared with analytics, which takes page views only from here'
	},
	IMAGES_URL: { schema: url, description: 'where browsers reach imgproxy; an origin of its own' },
	UPLOADS_URL: { schema: url, description: 'object storage that browsers upload to' },
	LIVE_URL: {
		schema: (value: string | undefined) => (value ? url(value) : ''),
		description: 'where browsers reach WebTransport of notification; empty without it'
	},
	IMGPROXY_KEY: { schema: hex, description: 'hex key imgproxy checks signatures with' },
	IMGPROXY_SALT: { schema: hex, description: 'hex salt imgproxy checks signatures with' }
});
