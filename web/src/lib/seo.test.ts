import { expect, test } from 'bun:test';
import { browsing, canonical, jsonLd, sitemap } from './seo.ts';

test('a title cannot close the block of structured data', () => {
	const html = jsonLd({ name: '</script><script>alert(1)</script>' });
	expect(html.match(/<\/script>/g)).toHaveLength(1);
	expect(html.match(/<script/g)).toHaveLength(1);
	expect(JSON.parse(html.replace(/^<script[^>]*>|<\/script>$/g, '')).name).toContain('</script>');
});

test('a page has one address, whatever was added to it', () => {
	const at = (path: string) => canonical(new URL(path, 'https://site.test'));
	expect(at('/projects/a?loader=fabric')).toBe('https://site.test/projects/a');
	expect(at('/search?type=mod&q=x')).toBe('https://site.test/search?type=mod');
	expect(at('/charts?type=mod')).toBe('https://site.test/charts');
});

test('search is found by its types, not by every mix of filters', () => {
	const at = (path: string) => browsing(new URL(path, 'https://site.test'));
	expect([at('/search'), at('/search?type=mod'), at('/search?type=mod&q=')]).toEqual([true, true, true]);
	expect([at('/search?q=x'), at('/search?type=mod&loader=fabric')]).toEqual([false, false]);
});

test('the sitemap is XML', () => {
	const xml = sitemap('https://site.test', [
		{ path: '/search?a=1&b=2' },
		{ path: '/x', changed: '2026-12-26' }
	]);
	expect(xml).toContain('<loc>https://site.test/search?a=1&amp;b=2</loc></url>');
	expect(xml).toContain('<loc>https://site.test/x</loc><lastmod>2026-12-26</lastmod>');
});
