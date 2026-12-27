/** Finds the page of an address among directories like `/dashboard/[slug]`. */
export function router(dirs: string[]) {
	const known = dirs
		// "~" comes after every letter, so that names go before parameters.
		.toSorted((a, b) => (a.replaceAll('[', '~') < b.replaceAll('[', '~') ? -1 : 1))
		.map((dir) => ({
			dir,
			names: [...dir.matchAll(/\[(\w+)[^\]]*\]/g)].map(([, name]) => name!),
			pattern: new RegExp(`^${dir.replace(/\[[^\]]+\]/g, '([^/]+)')}/?$`)
		}));
	return (path: string) => {
		for (const { dir, names, pattern } of known) {
			const found = pattern.exec(path);
			if (found)
				return {
					dir,
					params: Object.fromEntries(names.map((n, i) => [n, decodeURIComponent(found[i + 1]!)]))
				};
		}
	};
}

/** `/a/b` stands in `/a`, which stands in the root: whose layouts and data it has. */
export const above = (dir: string) => dir.split('/').map((_, i, parts) => parts.slice(0, i + 1).join('/'));

/** The action an address names, as `?/save`. */
export const actionOf = (url: URL) =>
	[...url.searchParams.keys()].find((key) => key.startsWith('/'))?.slice(1) ?? 'default';
