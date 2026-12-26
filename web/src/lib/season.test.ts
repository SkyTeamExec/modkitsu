import { expect, test } from 'bun:test';
import { SEASONS } from './season.ts';

const css = await Bun.file(new URL('../app.css', import.meta.url)).text();
/** The colours one rule gives to variables: [by day, by night]. */
const colours = (rule: string) =>
	Object.fromEntries(
		[...rule.matchAll(/--([\w-]+):\s*(?:light-dark\((#\w{6}), (#\w{6})\)|(#\w{6}));/g)].map(
			([, name, day, night, both]) => [name, [day ?? both, night ?? both]]
		)
	) as Record<string, [string, string]>;
const light = (hex: string) => {
	const [r, g, b] = [1, 3, 5].map((at) => {
		const c = parseInt(hex.slice(at, at + 2), 16) / 255;
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	});
	return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
};
const contrast = (a: string, b: string) => {
	const [dark, bright] = [light(a), light(b)].sort((x, y) => x - y);
	return (bright! + 0.05) / (dark! + 0.05);
};

const base = colours(css.slice(0, css.indexOf("[data-theme='light']")));
const scenery = ['ground', 'hill-1', 'hill-2', 'hill-3', 'cloud'];
const rules: [texts: string[], grounds: string[], least: number][] = [
	[['ink', 'ink-2', 'link'], [...scenery, 'surface', 'hover'], 4.5],
	[['ok', 'warn', 'bad'], ['surface', 'ground'], 4.5],
	[['ink'], ['marker'], 4.5],
	[['on-accent'], ['accent', 'accent-hover'], 4.5],
	// The edge of a control.
	[['line-strong'], ['surface'], 3]
];
const unreadable = (theme: typeof base, more: typeof rules = []) =>
	[...rules, ...more].flatMap(([texts, grounds, least]) =>
		texts.flatMap((text) =>
			grounds.flatMap((ground) =>
				[0, 1]
					.map((night) => ({ night, ratio: contrast(theme[text]![night]!, theme[ground]![night]!) }))
					.filter(({ ratio }) => ratio < least)
					.map(({ night, ratio }) => `${text} on ${ground}, ${night ? 'night' : 'day'}: ${ratio.toFixed(2)}`)
			)
		)
	);

test('everything can be read without a season', () => expect(unreadable(base)).toEqual([]));

for (const season of Object.keys(SEASONS))
	test(`everything can be read in ${season}, by day and by night`, () => {
		const start = css.indexOf(`.scene[data-season='${season}'] {`);
		const own = colours(css.slice(start, css.indexOf('}', start)));
		// It dresses the panels, the buttons and the home page, not only the scenery.
		for (const name of ['surface', 'hover', 'line', 'accent', 'link', 'marker', 'blaze', 'strap', 'edge'])
			expect(own[name]?.join()).not.toBe(base[name]?.join() ?? '');
		// Trees and snow stand behind text as well.
		const theme = { ...base, ...own, dark: ['#1a0d05', '#1a0d05'] as [string, string] };
		const more: typeof rules = [
			[['ink', 'ink-2', 'link'], ['top', 'tree', 'tree-2'], 4.5],
			[['dark'], ['blaze', 'blaze-2', 'glow', 'glow-2', 'dot'], 4.5]
		];
		expect(unreadable(theme, more)).toEqual([]);
	});
