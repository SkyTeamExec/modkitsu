import { expect, test } from 'bun:test';
import { startGtm } from './gtm';

function page() {
	const added: { src?: string }[] = [];
	const doc = { createElement: () => ({}), head: { append: (e: { src?: string }) => added.push(e) } };
	const win: { dataLayer?: unknown[] } = {};
	return { added, win, doc: doc as unknown as Document };
}

test('loads on the public site with every storage refused first', () => {
	const { added, win, doc } = page();
	startGtm('modkitsu.com', win, doc);
	const [consent, start] = win.dataLayer as [IArguments, { event: string }];
	expect([...consent].slice(0, 2)).toEqual(['consent', 'default']);
	expect(Object.values([...consent][2] as object).every((v) => v === 'denied')).toBe(true);
	expect(start.event).toBe('gtm.js');
	expect(added.map((e) => e.src)).toEqual(['https://www.googletagmanager.com/gtm.js?id=GTM-5JP7GZ2V']);
});

test('stays out of development and self-hosted copies', () => {
	const { added, win, doc } = page();
	startGtm('localhost', win, doc);
	expect(added).toEqual([]);
	expect(win.dataLayer).toBeUndefined();
});
