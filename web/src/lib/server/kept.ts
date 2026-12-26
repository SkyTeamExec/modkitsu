import type { RequestEvent } from '@sveltejs/kit';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;
const fresh = 30_000;

/**
 * What every page needs and administrators seldom change: asked for twice a minute at most, and the
 * last answer does while the service is down. After a change here call `forget`; other copies of this
 * server follow within `fresh`.
 */
export function kept<T>(first: T, ask: (event: Event) => Promise<T | undefined>) {
	let [at, value] = [-Infinity, first];
	return {
		forget: () => void (at = -Infinity),
		async get(event: Event) {
			if (Date.now() - at > fresh) {
				const answer = await ask(event);
				// Without an answer, ask again in five seconds and not for every page.
				at = answer === undefined ? Date.now() - fresh + 5000 : Date.now();
				value = answer ?? value;
			}
			return value;
		}
	};
}
