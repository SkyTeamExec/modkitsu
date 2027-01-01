export type Day = { day: string; checks: number; up: number };

const percent = (share: number) => `${(Math.floor(share * 10_000) / 100).toFixed(2)}%`;

/** The last 30 days up to today, and the share of all checks in them that were answered. */
export function uptime(measured: Day[], now: number) {
	const by = new Map(measured.map((d) => [d.day, d]));
	let checks = 0;
	let up = 0;
	const days = Array.from({ length: 30 }, (_, i) => {
		const day = new Date(now - (29 - i) * 86_400_000).toISOString().slice(0, 10);
		const d = by.get(day);
		if (!d?.checks) return { day, share: null, state: 'none' };
		checks += d.checks;
		up += d.up;
		const share = d.up / d.checks;
		return { day, share, state: share >= 0.999 ? 'good' : share >= 0.95 ? 'shaky' : 'bad' };
	});
	return { days, share: checks ? percent(up / checks) : null };
}
