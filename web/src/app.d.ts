import type { FetchResponse } from 'openapi-fetch';
import type { paths } from '#lib/api/schema.d.ts';
import type { Tag } from '#lib/server/tags.ts';

declare global {
	namespace App {
		interface Locals {
			/** GET /v1/me, kept for the length of one page view. */
			me?: Promise<FetchResponse<paths['/v1/me']['get'], object, `${string}/${string}`>>;
		}
		interface PageData {
			loaders?: Tag[];
			categories?: Tag[];
		}
	}
}
