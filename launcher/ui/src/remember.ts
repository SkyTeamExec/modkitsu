// What was found before is shown at once and asked again behind it, so that the pages do not wait and
// still say what the sites say now.
type Kept<T> = { at: number; value: Promise<T>; asking?: boolean };

export function remember<A, T>(
	ask: (args: A) => Promise<T>,
	{ fresh = 30_000, keep = 10 * 60_000, most = 100 } = {}
) {
	const kept = new Map<string, Kept<T>>();
	/** `newer` is called if what was returned is old and the answer has changed since. */
	return (args: A, newer?: (value: T) => void): Promise<T> => {
		const key = JSON.stringify(args);
		const known = kept.get(key);
		const age = known ? Date.now() - known.at : Infinity;
		if (known && age < fresh) return known.value;
		if (known && age < keep) {
			if (!known.asking) {
				known.asking = true;
				Promise.all([known.value, ask(args)]).then(
					([old, now]) => {
						kept.set(key, { at: Date.now(), value: Promise.resolve(now) });
						if (JSON.stringify(old) !== JSON.stringify(now)) newer?.(now);
					},
					// Without a connection the old answer stays.
					() => (known.asking = false)
				);
			}
			return known.value;
		}
		const value = ask(args);
		const mine = { at: Date.now(), value };
		kept.set(key, mine);
		// A failure is not an answer to keep.
		value.catch(() => kept.get(key) === mine && kept.delete(key));
		if (kept.size > most) kept.delete(kept.keys().next().value!);
		return value;
	};
}
