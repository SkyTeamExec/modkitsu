// What lib/server/api.ts puts before a path: here nothing, as bridge.ts takes all of them.
export const [
	ANALYTICS_URL,
	CATALOG_URL,
	COMMUNITY_URL,
	FILE_URL,
	FLEET_URL,
	IDENTITY_URL,
	MODERATION_URL,
	NOTIFICATION_URL,
	REVENUE_URL,
	SEARCH_URL
] = Array<string>(10).fill('');
export const [INGEST_TOKEN, LIVE_URL] = ['', ''];
