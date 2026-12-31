import type { components } from '#lib/api/schema.d.ts';
import { country } from '#lib/payouts.ts';

/** A server as players see it. */
export type Played = components['schemas']['ServerPage'];

/** Where it stands: what the owner says of it, else the country it connects from. */
export const place = (p: Pick<Played, 'location' | 'country'>) =>
	p.location || (p.country && country(p.country)) || 'Not said';

/** "3 days", "5 hours": the largest part is enough to know how steady it is. */
export function uptime(since: string | null, now = Date.now()): string {
	const minutes = since ? Math.floor((now - Date.parse(since)) / 60_000) : -1;
	if (minutes < 0) return '';
	const [n, unit] =
		minutes >= 1440
			? [Math.floor(minutes / 1440), 'day']
			: minutes >= 60
				? [Math.floor(minutes / 60), 'hour']
				: [minutes, 'minute'];
	return n ? `${n} ${unit}${n === 1 ? '' : 's'}` : 'Just started';
}

export const crowd = (p: Pick<Played, 'players' | 'players_most'>) =>
	p.players_most ? `${p.players} of ${p.players_most}` : String(p.players);

/** Names of sites that people know; of any other its address. */
const SITES: Record<string, string> = {
	...{ 'youtube.com': 'YouTube', 'tiktok.com': 'TikTok', 'instagram.com': 'Instagram', 'x.com': 'X' },
	...{ 'facebook.com': 'Facebook', 'twitch.tv': 'Twitch', 'github.com': 'GitHub', 'reddit.com': 'Reddit' }
};
export function siteOf(url: string): string {
	const host = URL.parse(url)?.host.replace(/^www\./, '') ?? url;
	return SITES[host] ?? host;
}
