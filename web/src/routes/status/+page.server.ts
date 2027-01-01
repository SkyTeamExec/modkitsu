import { api, PARTS } from '#lib/server/api.ts';

const up = async (url: string) => {
	try {
		return (await fetch(`${url}/readyz`, { signal: AbortSignal.timeout(3000) })).ok;
	} catch {
		return false;
	}
};

// Kept a short while, so that many who look at once ask once.
let kept: { at: number; parts: { name: string; up: boolean }[] } | undefined;

export async function load(event) {
	if (!kept || Date.now() - kept.at > 30_000) {
		const parts = PARTS.map(async ([name, url]) => ({ name, up: await up(url) }));
		kept = { at: Date.now(), parts: await Promise.all(parts) };
	}
	// A hosting service that is away already shows above.
	const relays = await api(event)
		.GET('/v1/status')
		.then((answer) => answer.data?.relays ?? [])
		.catch(() => []);
	return { parts: kept.parts, checked: kept.at, relays };
}
