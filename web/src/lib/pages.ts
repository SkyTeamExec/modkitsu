/** The numbers to offer in a list of `last` pages: the ends, and what is around the current one. */
export function numbers(current: number, last: number): (number | null)[] {
	const near = [1, current - 1, current, current + 1, last];
	if (current <= 3) near.push(2, 3, 4);
	if (current >= last - 2) near.push(last - 1, last - 2, last - 3);
	const shown = [...new Set(near)].filter((n) => n >= 1 && n <= last).sort((a, b) => a - b);
	return shown.flatMap((n, i) => {
		const gap = n - (shown[i - 1] ?? 0) - 1;
		// A gap of one page is no shorter than that page.
		return gap === 0 ? [n] : gap === 1 ? [n - 1, n] : [null, n];
	});
}

/**
 * Lists with cursors know only the page after this one. What a person has already seen is kept in
 * this tab, so that they can go back to page 2 of 7. The first page has the cursor ''.
 */
export function remember(known: string[], cursor: string, next: string | null): string[] {
	const at = cursor ? known.indexOf(cursor) : 0;
	// Somebody was sent into the middle of the list: nothing is known of its pages.
	if (at < 0) return [];
	const before = known.length ? known.slice(0, at + 1) : [''];
	if (!next) return before;
	return known[at + 1] === next ? known : [...before, next];
}

type Address = { pathname: string; searchParams: { get(name: string): string | null; toString(): string } };
const key = (url: Address) => {
	const rest = new URLSearchParams(url.searchParams.toString());
	rest.delete('cursor');
	return `pages:${url.pathname}?${rest}`;
};
export function visited(url: Address): string[] {
	try {
		return JSON.parse(sessionStorage.getItem(key(url)) ?? '[]');
	} catch {
		return [];
	}
}
export function visit(url: Address, next: string | null): string[] {
	const pages = remember(visited(url), url.searchParams.get('cursor') ?? '', next);
	try {
		sessionStorage.setItem(key(url), JSON.stringify(pages));
	} catch {
		// Without storage there is still the next page.
	}
	return pages;
}

const part = (url?: URL | null) => url?.pathname.split('/').slice(1, 3).join('/');

/** Whether a trip leads to another page, not to other results or another tab of the same one. */
export const elsewhere = (from: URL, to: URL) => part(from) !== part(to);
