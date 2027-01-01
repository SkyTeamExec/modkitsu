type Friend = { name: string; state: 'friend' | 'asked' | 'asks'; online: boolean };

/** Those who ask, those who are there now, and everybody else by name. */
export function grouped<F extends Friend>(list: F[]) {
	const sorted = [...list].sort((a, b) => a.name.localeCompare(b.name));
	return {
		asks: sorted.filter((f) => f.state === 'asks'),
		online: sorted.filter((f) => f.state === 'friend' && f.online),
		others: sorted.filter((f) => f.state === 'asked' || (f.state === 'friend' && !f.online))
	};
}
