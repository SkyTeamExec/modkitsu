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
