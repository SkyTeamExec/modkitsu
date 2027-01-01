import { expect, test } from 'bun:test';
import { payWindow } from './pay.ts';

const browser = (win: unknown) => ((globalThis as { window?: unknown }).window = { open: () => win });

test('PayPal opens in the small window', () => {
	const win = { closed: false, location: { href: '' } };
	browser(win);
	const left: string[] = [];
	payWindow((url) => left.push(url)).go('https://www.paypal.com/x');
	expect(win.location.href).toBe('https://www.paypal.com/x');
	expect(left).toEqual([]);
});

test('a blocked or closed window sends the page there instead', () => {
	for (const win of [null, { closed: true, location: { href: '' } }]) {
		browser(win);
		const left: string[] = [];
		payWindow((url) => left.push(url)).go('https://www.paypal.com/x');
		expect(left).toEqual(['https://www.paypal.com/x']);
	}
});
