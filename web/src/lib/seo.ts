export const SITE = 'ModKitsu';
export const TAGLINE = 'Mods, plugins and packs for Minecraft: Java Edition';

export type Card = { url: string; width: number; height: number; alt: string };

/** For `{@html}`: titles and summaries are typed by strangers, and `</script>` would end the block. */
export const jsonLd = (data: object) =>
	`<script type="application/ld+json">${JSON.stringify(data).replaceAll('<', '\\u003c')}</` + 'script>';

type Address = Pick<URL, 'origin' | 'pathname'> & {
	searchParams: Iterable<[string, string]> & { get(name: string): string | null };
};
/** The one address of a page in search results. Of the filters of a list only the type makes another page. */
export function canonical(url: Address): string {
	const type = url.pathname === '/search' && url.searchParams.get('type');
	return url.origin + url.pathname + (type ? `?type=${encodeURIComponent(type)}` : '');
}

/** Whether a page of search is worth finding: all projects or one type, not every mix of filters. */
export const browsing = (url: Address) =>
	[...url.searchParams].every(([name, value]) => name === 'type' || !value);

export type Entry = { path: string; changed?: string };
export function sitemap(origin: string, entries: Entry[]): string {
	const safe = (text: string) => text.replaceAll('&', '&amp;').replaceAll('<', '&lt;');
	const rows = entries.map(
		({ path, changed }) =>
			`<url><loc>${safe(origin + path)}</loc>${changed ? `<lastmod>${safe(changed)}</lastmod>` : ''}</url>`
	);
	return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${rows.join('\n')}\n</urlset>\n`;
}
