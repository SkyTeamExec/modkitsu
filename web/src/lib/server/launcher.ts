import { kept } from '#lib/server/kept.ts';

const releases = 'https://github.com/SkyTeamExec/modkitsu/releases';
export const SYSTEMS = ['windows', 'mac', 'linux', 'deb'] as const;
export type Release = {
	version: string;
	files: Partial<Record<(typeof SYSTEMS)[number], { url: string; size: number; sha256: string }>>;
};

/** What the release workflow wrote about the newest launcher (.github/workflows/launcher.yml). */
export function parse(source: unknown): Release | null {
	const { version, files } = (source ?? {}) as { version?: unknown; files?: Record<string, never> };
	if (typeof version !== 'string' || !/^\d+\.\d+\.\d+$/.test(version)) return null;
	const found: Release = { version, files: {} };
	for (const system of SYSTEMS) {
		const { url, size, sha256 } = (files?.[system] ?? {}) as Record<string, unknown>;
		if (typeof url === 'string' && url.startsWith(`${releases}/download/`) && typeof size === 'number')
			found.files[system] = { url, size, sha256: String(sha256) };
	}
	return Object.keys(found.files).length ? found : null;
}

// null: nothing was released yet, or GitHub cannot be reached. The page then says where to look.
const newest = kept<Release | null>(null, async () => {
	try {
		const answer = await fetch(`${releases}/latest/download/launcher.json`, {
			signal: AbortSignal.timeout(4000)
		});
		return answer.ok ? parse(await answer.json()) : null;
	} catch (cause) {
		console.warn('no word about the launcher from GitHub', cause);
		return null;
	}
});
export const newestLauncher = (event: Parameters<typeof newest.get>[0]) => newest.get(event);
