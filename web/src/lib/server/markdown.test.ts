import { expect, test } from 'bun:test';
import { markdown } from './markdown.ts';

test('keeps what authors write', () => {
	expect(markdown('# Title\n\nSome **bold** `code`')).toBe(
		'<h2>Title</h2>\n<p>Some <strong>bold</strong> <code>code</code></p>\n'
	);
	expect(markdown('|a|b|\n|-|-|\n|1|2|')).toContain('<td>1</td>');
	// Only real tables get the scrolling box, and an unclosed one closes it.
	expect(markdown('`<table>`')).not.toContain('<div');
	expect(markdown('<table><tr><td>x')).toEndWith('</table></div>');
});

test.each([
	'<script>alert(1)</script>',
	'<img src=x onerror=alert(1)>',
	'<svg onload=alert(1)>',
	'<a href="javascript:alert(1)">x</a>',
	'[x](javascript:alert(1))',
	'[x](data:text/html,<script>alert(1)</script>)',
	'![x](javascript:alert(1))',
	'<iframe src="https://example.com"></iframe>',
	'<p style="position:fixed" id="nav" class="button" onclick="alert(1)">x</p>',
	'<form action="https://example.com"><input name="password"></form>',
	'<a href="//example.com">x</a>',
	'[x](https://example.com/"onmouseover="alert(1))',
	'<style>*{display:none}</style>'
])('removes %s', (source) => {
	// Escaped text is harmless, so only real tags and attributes count.
	const tags = markdown(source).match(/<[^>]*>/g) ?? [];
	for (const tag of tags) {
		expect(tag).not.toMatch(/<(script|img|svg|iframe|form|input|style)/i);
		expect(tag).not.toMatch(/\s(on\w+|style|id|class)=/i);
		expect(tag).not.toMatch(/href="(?!https?:)([^"]*:|\/\/)/i);
	}
});

test('images come through our own server, with the size the author gave', () => {
	const show = (source: string) => markdown(source, (url) => `https://img.test/${btoa(url)}`);
	const cave = `https://img.test/${btoa('https://example.com/a.png')}`;
	expect(show('![Cave](https://example.com/a.png)')).toBe(
		`<p><img src="${cave}" alt="Cave" loading="lazy" decoding="async" /></p>\n`
	);
	expect(show('[![Build](https://example.com/a.png)](https://example.com/ci)')).toBe(
		`<p><a href="https://example.com/ci" rel="nofollow ugc noopener noreferrer"><img src="${cave}" alt="Build" loading="lazy" decoding="async" /></a></p>\n`
	);
	expect(show('<p align="center"><img width="50%" src="https://example.com/a.png"></p>')).toBe(
		`<p align="center"><img src="${cave}" alt="" width="50%" loading="lazy" decoding="async" /></p>`
	);
	// A width is a number, and nothing else of the author gets into the tag.
	const odd = show('<img src="https://example.com/a.png" width="1;x" style="x" class="button" onload="x">');
	expect(odd).toBe(`<img src="${cave}" alt="" loading="lazy" decoding="async" />`);
	// What our server would not fetch stays a link, or goes.
	// A film becomes a link: a player here would tell its host who reads the page.
	expect(show('<iframe src="https://www.youtube.com/embed/aB-c_1?x=1" onload="x"></iframe>')).toBe(
		'<a href="https://www.youtube.com/watch?v=aB-c_1" rel="nofollow ugc noopener noreferrer">Watch the video</a>'
	);
	expect(show('<iframe src="javascript:alert(1)"></iframe><iframe src="https://evil.test/x"></iframe>')).toBe(
		''
	);
	expect(show('![x](http://example.com/a.png)')).toContain('<a href="http://example.com/a.png"');
	expect(show('![x](/v1/auth/logout)')).not.toContain('<img');
	for (const bad of ['javascript:alert(1)', 'data:image/svg+xml,<svg>', '//example.com/a.png', 'https://'])
		expect(show(`![x](<${bad}>)`)).not.toContain('<img');
});

test('images become links, and never links inside links', () => {
	expect(markdown('![Cave](https://example.com/a.png)')).toBe(
		'<p><a href="https://example.com/a.png" rel="nofollow ugc noopener noreferrer">Cave</a></p>\n'
	);
	expect(markdown('[![Build](https://example.com/a.svg)](https://example.com/ci)')).toBe(
		'<p><a href="https://example.com/ci" rel="nofollow ugc noopener noreferrer">Build</a></p>\n'
	);
});

test('nesting too deep for the parser is shown as text', () => {
	const source = '>'.repeat(20000) + ' <b>a';
	expect(markdown(source)).toBe(`<p>${'&gt;'.repeat(20000)} &lt;b&gt;a</p>`);
});
