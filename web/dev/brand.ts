// Draws everything in brand/, the icons in static/ and the pictures of the launcher's installer, from the hills the site itself uses and the
// pictures of the mascot that `bun run mascot` made. Run `bun run brand` after changing one of them; it needs Google Chrome.
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, resolve } from 'node:path';
import { chromium } from '@playwright/test';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import type { Component } from 'svelte';
import { createServer } from 'vite';
import type { Season } from '../src/lib/season.ts';
import { SHAPE } from '../src/lib/fox/clips.ts';

const out = (path: string) => resolve(import.meta.dirname, '../../brand', path);
const site = (path: string) => resolve(import.meta.dirname, '../static', path);

/** The mark on a grid of 64: a cube seen corner-on that is a fox's head. */
const face = {
	brow: 'M32 16 56 28 32 40 8 28Z',
	left: 'M8 28 32 40V63L8 51Z',
	right: 'M56 28 32 40V63L56 51Z',
	earLeft: 'M8 28V3L26 19Z',
	earRight: 'M56 28V3L38 19Z',
	inLeft: 'M12.5 23.5V12.5L20.5 19.5Z',
	inRight: 'M51.5 23.5V12.5L43.5 19.5Z',
	cheekLeft: 'M8 40 32 52V63L8 51Z',
	cheekRight: 'M56 40 32 52V63L56 51Z',
	eyes: 'M14 35 20 38V44L14 41ZM50 35 44 38V44L50 41Z',
	nose: 'M26 49 32 46 38 49 32 55Z'
};
const p = (fill: string, ...d: string[]) => `<path fill="${fill}" d="${d.join('')}"/>`;
const mark =
	p('#f2701d', face.earLeft, face.left) +
	p('#c9520a', face.earRight, face.right) +
	p('#7a3a26', face.inLeft) +
	p('#5c2817', face.inRight) +
	p('#ff8f45', face.brow) +
	p('#ffe3cd', face.cheekLeft) +
	p('#efc3a2', face.cheekRight) +
	p('#1f2330', face.eyes, face.nose);
/** For 16 pixels: nothing smaller than a pixel is left in it. */
const small =
	p('#f2701d', face.earLeft, face.left) +
	p('#c9520a', face.earRight, face.right) +
	p('#ff8f45', face.brow) +
	p('#ffe3cd', face.cheekLeft) +
	p('#efc3a2', face.cheekRight) +
	p('#1f2330', 'M13 33 21 37V45L13 41ZM51 33 43 37V45L51 41ZM24 49 32 45 40 49 32 57Z');
/** In one colour the faces are told apart by the gaps between them. */
const one = (ink: string) =>
	`<path fill="${ink}" fill-rule="evenodd" d="M8 3 25 18 32 14.5 39 18 56 3V26.5L32 38.5 8 26.5ZM8 30 30.5 41.2V46.2L25 49 30.5 54.2V63L8 51.5ZM56 30 33.5 41.2V46.2L39 49 33.5 54.2V63L56 51.5ZM14 36.5V42L20 45V39.5ZM50 36.5V42L44 45V39.5Z"/>`;
/** "ModKitsu" in Host Grotesk at weight 800 (OFL), as outlines: 594 wide, capitals 100 high. */
const letters =
	'M6.7 100V0H30.7L65.4 83.7L57 84.9L91.6 0H115.4V100H95.4V15.4L102.1 20.4L69.1 100H53.1L20 20.4L26.7 15.4V100ZM161.1 101.7Q150.4 101.7 141.7 97Q133.1 92.3 128 83.9Q122.9 75.4 122.9 64.6Q122.9 53.6 128 45.2Q133.1 36.9 141.8 32.1Q150.5 27.4 161.1 27.4Q171.8 27.4 180.4 32.1Q189.1 36.9 194.2 45.2Q199.2 53.6 199.2 64.6Q199.2 75.4 194.2 83.9Q189.1 92.3 180.4 97Q171.8 101.7 161.1 101.7ZM161.1 84.4Q165.9 84.4 169.9 82.2Q173.9 80 176.3 75.6Q178.7 71.2 178.7 64.6Q178.7 58 176.2 53.6Q173.8 49.1 169.9 46.9Q165.9 44.7 161.2 44.7Q156.4 44.7 152.4 46.9Q148.3 49.2 145.9 53.6Q143.5 57.9 143.5 64.6Q143.5 71.1 145.9 75.6Q148.2 80 152.3 82.2Q156.3 84.4 161.1 84.4ZM237.6 101.7Q227.7 101.7 219.8 96.9Q211.9 92 207.3 83.5Q202.7 75 202.7 64.4Q202.7 53.7 207.3 45.4Q211.9 37 219.8 32.2Q227.7 27.4 237.6 27.4Q245.5 27.4 251.2 30.3Q257 33.1 260.6 38.3V-2.9H280.6V100H260.6V90.3Q257.3 94.9 251.8 98.3Q246.3 101.7 237.6 101.7ZM242.2 84.3Q247.7 84.3 252 81.7Q256.3 79.1 258.7 74.6Q261.2 70.1 261.2 64.6Q261.2 58.9 258.7 54.4Q256.3 50 252 47.4Q247.7 44.9 242.2 44.9Q236.7 44.9 232.4 47.4Q228 50 225.6 54.4Q223.2 58.7 223.2 64.4Q223.2 70.1 225.6 74.6Q228 79.1 232.4 81.7Q236.7 84.3 242.2 84.3ZM290.5 100V0H310.5V39L346.3 0H370.8L334.1 39.6L372 100H347.5L319.8 55L310.5 65V100ZM376.8 100V29.1H396.8V100ZM377.6 17.9V-0.7H396.2V17.9ZM435 100Q427.6 100 422.5 98.3Q417.4 96.6 414.9 91.6Q412.3 86.7 412.3 77.4V45.9H400.1V29.1H412.3V9.7H432.3V29.1H449.7V45.9H432.3V75Q432.3 78.3 433 80Q433.7 81.7 435.6 82.4Q437.6 83 440.9 83H449.3V100ZM483.7 101.7Q469.4 101.7 460.2 95Q451.1 88.3 449.9 77.4H470.4Q471.4 81.6 475.2 84.1Q479.1 86.6 484.4 86.6Q490.2 86.6 493.3 84.5Q496.4 82.4 496.4 79.4Q496.4 77 494.1 75.5Q491.8 74 486.2 73.4Q484.2 73.1 480.7 72.6Q477.2 72 475.1 71.6Q469.1 70.4 464.2 67.8Q459.2 65.1 456.4 60.8Q453.5 56.4 453.5 50.1Q453.5 40.6 460.7 34Q467.8 27.4 481.7 27.4Q495.7 27.4 503.7 33.6Q511.8 39.7 512.8 50.6H493.5Q493.1 46.7 489.7 44.7Q486.2 42.7 481.8 42.7Q476.4 42.7 473.7 44.6Q470.9 46.4 470.9 49.1Q470.9 53.6 479.8 55.1Q481.1 55.3 483.4 55.6Q485.8 56 488.3 56.4Q490.8 56.7 492.2 57Q496.5 57.6 500.6 58.9Q504.7 60.3 507.9 62.6Q511.1 64.9 512.9 68.6Q514.8 72.3 514.8 77.7Q514.8 84.9 511.2 90.3Q507.7 95.7 500.7 98.7Q493.8 101.7 483.7 101.7ZM546.7 101.7Q534.5 101.7 527.5 93.2Q520.5 84.7 520.5 68.7V29.1H540.3V66.9Q540.3 75.6 543.6 80.2Q546.9 84.9 553.5 84.9Q560.6 84.9 564.5 79.8Q568.5 74.7 568.5 65.7V29.1H588.5V100H568.5V89.9Q565.3 95.3 560 98.5Q554.6 101.7 546.7 101.7Z';
const word = (ink: string) => `<path fill="${ink}" d="${letters}"/>`;
const svg = (box: string, body: string, size = '') =>
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="${box}"${size}>${body}</svg>`;
const NIGHT = '#13232b';
const DAY = '#fffaf5';
const lockup = (ink: string, head = mark) =>
	svg(
		'0 0 800 160',
		`<g transform="translate(4 7) scale(2.3)">${head}</g><g transform="translate(180 36) scale(1.02)">${word(ink)}</g>`
	);
const stacked = (ink: string) =>
	svg(
		'0 0 640 520',
		`<g transform="translate(150 4) scale(5.3)">${mark}</g><g transform="translate(23 392)">${word(ink)}</g>`
	);
/** The mark on a tile; `room` is how much of the tile it fills. */
const tile = (room: number, round: number) =>
	svg(
		'0 0 512 512',
		`<rect width="512" height="512" rx="${round}" fill="${NIGHT}"/><g transform="translate(${256 - 32 * room} ${256 - 33 * room}) scale(${room})">${mark}</g>`
	);

// Svelte alone and not vite.config.ts: SvelteKit would write its generated files again, under the feet
// of a dev server that is running.
const server = await createServer({
	root: resolve(import.meta.dirname, '..'),
	configFile: false,
	cacheDir: resolve(tmpdir(), 'modkitsu-brand'),
	optimizeDeps: { noDiscovery: true },
	plugins: [
		svelte({ configFile: false }),
		{
			name: 'no-page',
			enforce: 'pre',
			resolveId: (id) => (id === '$app/state' ? '\0page' : undefined),
			load: (id) => (id === '\0page' ? 'export const page = { data: {} };' : undefined)
		}
	],
	server: { middlewareMode: true, ws: false },
	appType: 'custom',
	logLevel: 'error'
});
const { render } = await server.ssrLoadModule('svelte/server');
const load = async (path: string) => {
	const { default: part } = (await server.ssrLoadModule(`/src/lib/${path}`)) as { default: Component };
	return (props: object) => String(render(part, { props }).body).replace(/<!--.*?-->/g, '');
};
const [posed, land] = [await load('components/Fox.svelte'), await load('components/Land.svelte')];
/** A file outside the site has no custom properties and no dark half. */
const plain = (html: string) =>
	html
		.replace(/light-dark\((#\w+), #\w+\)/g, '$1')
		.replaceAll('var(--strap)', '#f2701d')
		.replace(/<path class="ground[^>]*>(<\/path>)?/, '')
		.replace(/class="missing[^"]*"/, 'stroke="#8a97a0"')
		.replace(/ (class|aria-hidden)="[^"]*"/g, '');
/** The mascot as `bun run mascot` drew it for printing: by what it does, or for a season. */
const drawn = async (name: string) =>
	`data:image/webp;base64,${await readFile(out(`mascot/${name}.webp`), 'base64')}`;
/** Without the air around it, which is there for the tail and the arms. */
const girl = async (name: string) =>
	svg('9 0 74 104', `<image href="${await drawn(name)}" width="${(110 * SHAPE).toFixed(2)}" height="110"/>`);

let edges = 0;
const browser = await chromium.launch({ channel: 'chrome' });
const page = await browser.newPage();
const save = async (path: string, data: string | Buffer) => {
	await mkdir(dirname(path), { recursive: true });
	await writeFile(path, data);
};
const shape = (drawing: string) => /viewBox="(\S+) (\S+) (\S+) (\S+)"/.exec(drawing)!.slice(1).map(Number);
/** A picture of the drawing, `width` pixels wide, see-through where nothing is drawn. */
async function png(drawing: string, width: number) {
	const [, , w, h] = shape(drawing) as [number, number, number, number];
	const height = Math.round((width * h) / w);
	await page.setViewportSize({ width, height });
	await page.setContent(`<style>*{margin:0}svg{display:block;width:100vw;height:100vh}</style>${drawing}`);
	return page.screenshot({ omitBackground: true });
}
async function both(name: string, drawing: string, width: number) {
	await save(out(`${name}.svg`), drawing + '\n');
	await save(out(`${name}.png`), await png(drawing, width));
}

// ---- The logo
await both('logo/mark', svg('0 0 64 64', mark), 1024);
await both('logo/mark-dark', svg('0 0 64 64', one(NIGHT)), 1024);
await both('logo/mark-light', svg('0 0 64 64', one(DAY)), 1024);
await both('logo/logo', lockup(NIGHT), 1600);
await both('logo/logo-on-dark', lockup(DAY), 1600);
await both('logo/logo-one-colour', lockup(NIGHT, one(NIGHT)), 1600);
await both('logo/logo-stacked', stacked(NIGHT), 1280);
await both('logo/logo-stacked-on-dark', stacked(DAY), 1280);
await both('logo/avatar', tile(6, 0), 1024);

// ---- The icons of the site
await save(site('favicon.svg'), svg('0 0 64 64', small) + '\n');
await save(site('icon-192.png'), await png(tile(6.6, 112), 192));
await save(site('icon-512.png'), await png(tile(6.6, 112), 512));
// Android cuts a circle out of this one, iOS rounds its corners.
await save(site('icon-maskable-512.png'), await png(tile(5, 0), 512));
await save(site('apple-touch-icon.png'), await png(tile(6, 0), 180));
const sizes = [16, 32, 48];
const icons = [];
for (const size of sizes) icons.push(await png(svg('0 0 64 64', size === 48 ? mark : small), size));
// An .ico is a table of PNG files.
const head = Buffer.alloc(6 + 16 * sizes.length);
head.writeUInt16LE(1, 2);
head.writeUInt16LE(sizes.length, 4);
let at = head.length;
for (const [n, icon] of icons.entries()) {
	head.set([sizes[n]!, sizes[n]!, 0, 0, 1, 0, 32, 0], 6 + 16 * n);
	head.writeUInt32LE(icon.length, 14 + 16 * n);
	head.writeUInt32LE(at, 18 + 16 * n);
	at += icon.length;
}
await save(site('favicon.ico'), Buffer.concat([head, ...icons]));

// ---- The mascot
const cut: Record<string, string> = {};
for (const name of ['hello', 'lost', 'empty', 'snow', 'lunar', 'spring', 'autumn'])
	cut[name] = await girl(name);
const print = await drawn('carry');
const crate = svg(
	'16 -26 82 124',
	plain(posed({ pose: 'carry', season: 'none' }))
		.replace(/^\s*<svg[^>]*>|<\/svg>\s*$/g, '')
		.replace(/href="[^"]*"/, () => `href="${print}"`)
);

// ---- Pictures with the hills
const css = await readFile(resolve(import.meta.dirname, '../src/app.css'), 'utf8');
const hills = /<style>([\s\S]*)<\/style>/.exec(
	await readFile(resolve(import.meta.dirname, '../src/lib/components/Land.svelte'), 'utf8')
)![1]!;
const font = await readFile(
	resolve(
		import.meta.dirname,
		'../node_modules/@fontsource-variable/host-grotesk/files/host-grotesk-latin-wght-normal.woff2'
	),
	'base64'
);
const stars = [
	60, 40, 150, 90, 235, 60, 330, 110, 410, 30, 520, 75, 610, 45, 700, 100, 790, 60, 860, 120, 1010, 80
];
type Scene = {
	width: number;
	height: number;
	dark?: boolean;
	season?: Season;
	content: string;
	ground?: number;
};
async function paint({ width, height, dark, season = 'none', content, ground = 0.5 }: Scene) {
	await page.setViewportSize({ width, height });
	await page.setContent(`<!doctype html><html data-theme="${dark ? 'dark' : 'light'}"><style>${css}
		@font-face{font-family:Brand;src:url(data:font/woff2;base64,${font});font-weight:300 800}
		*{box-sizing:border-box;margin:0}html,body{width:100%;height:100%;overflow:hidden;background:none}
		.scene{position:relative;width:100%;height:100%;overflow:hidden;font-family:Brand;color:var(--ink);background:linear-gradient(var(--air),var(--ground) 70%)}
		.hills{position:absolute;inset:auto 0 0;height:${ground * 100}%;${hills.replace(/^\s*svg \{/m, '& svg {')}}
		.abs{position:absolute}.abs svg{display:block;width:100%}
		h1,p{color:var(--ink);letter-spacing:-.02em}
		</style><div class="scene" data-season="${season}">
		<svg class="abs" style="inset:0;width:100%;height:100%" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMin slice">
		${dark ? stars.flatMap((x, n) => (n % 2 ? [] : [`<rect x="${x}" y="${stars[n + 1]}" width="3" height="3" fill="#7583ae"/>`])).join('') : ''}
		<path fill="var(--cloud)" d="M770 54h32V38h64v16h48v16h32v16H738V70h32Z"/></svg>
		<div class="hills">${land({ season })}</div>${content}</div></html>`);
	await page.evaluate(() => document.fonts.ready);
	return page.screenshot();
}
const scene = async (path: string, what: Scene) => save(path, await paint(what));
const put = (style: string, inside: string) => `<div class="abs" style="${style}">${inside}</div>`;
const sun = (dark?: boolean) =>
	svg(
		'0 0 64 64',
		dark
			? '<path fill="#2c3754" opacity=".5" d="M0 0h64v64H0z"/><path fill="#c9d3ee" d="M10 10h44v44H10z"/><path fill="#a9b6da" d="M18 18h10v10H18zM38 30h8v8h-8zM24 40h8v8h-8z"/>'
			: '<path fill="#ffd9a0" opacity=".45" d="M0 0h64v64H0z"/><path fill="#ffc46b" d="M10 10h44v44H10z"/><path fill="#ffb347" d="M10 32h22v22H10zM32 10h22v22H32z" opacity=".5"/>'
	);
const TAGLINE = 'Mods, plugins and packs for Minecraft: Java Edition';
const POINTS = 'Open source. Every file is scanned before anyone can download it.';
const ink = (dark?: boolean) => (dark ? DAY : NIGHT);
/** The card that is shown where somebody shares a link. */
const card = (width: number, height: number, dark?: boolean) => {
	const u = width / 1200;
	return {
		...{ width, height, dark, ground: 0.46 },
		content:
			put(`left:${72 * u}px;top:${70 * u}px;width:${560 * u}px`, lockup(ink(dark))) +
			put(
				`left:${76 * u}px;top:${212 * u}px;width:${600 * u}px`,
				`<p style="font:750 ${50 * u}px/1.08 Brand;text-wrap:balance">${TAGLINE}</p>
				<p style="font:500 ${25 * u}px/1.4 Brand;margin-top:${22 * u}px;max-width:${500 * u}px;letter-spacing:0">${POINTS}</p>`
			) +
			put(`right:${70 * u}px;top:${56 * u}px;width:${104 * u}px`, sun(dark)) +
			put(`right:${90 * u}px;bottom:${50 * u}px;width:${320 * u}px`, crate)
	};
};
await scene(site('og.png'), card(1200, 630));
await scene(out('social/github.png'), card(1280, 640));
const banner = (dark?: boolean): Scene => ({
	...{ width: 1600, height: 480, dark, ground: 0.52 },
	content:
		put('left:80px;top:88px;width:640px', lockup(ink(dark))) +
		put(
			'left:86px;top:236px;width:640px',
			`<p style="font:650 34px/1.25 Brand;text-wrap:balance">${TAGLINE}</p>`
		) +
		put('right:90px;top:44px;width:100px', sun(dark)) +
		put('right:230px;bottom:30px;width:265px', crate)
});
await scene(out('social/readme-light.png'), banner());
await scene(out('social/readme-dark.png'), banner(true));
const wide = (width: number, height: number): Scene => ({
	...{ width, height, ground: 0.55 },
	content:
		put(`left:50%;top:${height * 0.16}px;width:${width * 0.4}px;translate:-50%`, lockup(NIGHT)) +
		put(`right:${width * 0.06}px;bottom:${height * 0.09}px;width:${height * 0.5}px`, cut.hello!) +
		put(`left:${width * 0.07}px;top:${height * 0.1}px;width:${width * 0.06}px`, sun())
});
await scene(out('social/header-x.png'), wide(1500, 500));
await scene(out('social/banner-discord.png'), wide(960, 540));

// ---- The installer of the launcher for Windows, which reads nothing but .bmp
const app = (path: string) => resolve(import.meta.dirname, '../../launcher/app/icons', path);
async function bmp(picture: Buffer, width: number, height: number) {
	const rgba = await page.evaluate(
		async ([url, w, h]) => {
			const image = new Image();
			image.src = url;
			await image.decode();
			const brush = Object.assign(document.createElement('canvas'), { width: w, height: h }).getContext(
				'2d'
			)!;
			brush.drawImage(image, 0, 0);
			return [...brush.getImageData(0, 0, w, h).data];
		},
		[`data:image/png;base64,${picture.toString('base64')}`, width, height] as const
	);
	// 24 bits a pixel, blue first, from the bottom row up, each row filled to four bytes.
	const row = Math.ceil((width * 3) / 4) * 4;
	const file = Buffer.alloc(54 + row * height);
	file.write('BM');
	file.writeUInt32LE(file.length, 2);
	file.writeUInt32LE(54, 10);
	file.writeUInt32LE(40, 14);
	file.writeInt32LE(width, 18);
	file.writeInt32LE(height, 22);
	file.writeUInt16LE(1, 26);
	file.writeUInt16LE(24, 28);
	for (let y = 0; y < height; y++)
		for (let x = 0; x < width; x++) {
			const from = (y * width + x) * 4;
			file.set([rgba[from + 2]!, rgba[from + 1]!, rgba[from]!], 54 + (height - 1 - y) * row + x * 3);
		}
	return file;
}
// White, as the bar it stands in.
const bar = svg('0 0 150 57', p('#ffffff', 'M0 0h150v57H0z') + place(lockup(NIGHT), 8, 15, 134));
await save(app('installer-header.bmp'), await bmp(await png(bar, 150), 150, 57));
const side: Scene = {
	...{ width: 164, height: 314, ground: 0.3 },
	content:
		put('left:27px;top:22px;width:110px', stacked(NIGHT)) +
		put('left:27px;bottom:14px;width:110px', cut.hello!)
};
await save(app('installer-side.bmp'), await bmp(await paint(side), 164, 314));

// ---- The banner of each post in the news, named after its address
const post = (slug: string) => site(`news/${slug}.png`);
const size = { width: 1200, height: 630, ground: 0.46 };
const lights = (y: number, colours: string[]) =>
	colours.map((c, n) => p(c, `M${40 + n * 22} ${y + 22}h12v12h-12z`)).join('');
/** A cabinet of three machines, as somebody would build it out of blocks. */
const machines = svg(
	'0 0 260 330',
	p('#1b2540', 'M0 0h260v330H0z') +
		[20, 120, 220]
			.map(
				(y, n) =>
					p('#33415f', `M20 ${y}h220v90H20z`) +
					p('#26324c', `M20 ${y + 60}h220v30H20z`) +
					lights(
						y,
						[
							['#7ad191', '#7ad191', '#ffb347'],
							['#7ad191', '#4a6fa5'],
							['#ff8f45', '#7ad191']
						][n]!
					) +
					p('#51628a', `M150 ${y + 22}h70v8h-70zM150 ${y + 38}h70v8h-70z`)
			)
			.join('')
);
await scene(post('host-it-yourself'), {
	...{ ...size, dark: true },
	content:
		put('right:110px;top:56px;width:96px', sun(true)) +
		put('left:110px;bottom:70px;width:300px', machines) +
		put('right:230px;bottom:50px;width:330px', crate)
});
// The same place by day and by night, cut along one line.
const twice = (dark: boolean) =>
	paint({
		...{ ...size, dark },
		content:
			put(`${dark ? 'right:120px' : 'left:120px'};top:56px;width:104px`, sun(dark)) +
			put('left:440px;bottom:40px;width:320px', cut.hello!)
	});
const [day, night] = [await twice(false), await twice(true)];
const layer = (picture: Buffer, clip: string) =>
	`<img style="position:absolute;inset:0;clip-path:${clip}" src="data:image/png;base64,${picture.toString('base64')}">`;
await page.setContent(
	`<style>*{margin:0}</style>${layer(day, 'none')}${layer(night, 'polygon(62% 0,100% 0,100% 100%,47% 100%)')}`
);
await save(post('new-look'), await page.screenshot());
/** Six keys of different makers, all for the one door. */
const key = (colour: string, shade: string) =>
	svg(
		'0 0 60 130',
		`<path fill="${colour}" fill-rule="evenodd" d="M0 0h60v60H0zM20 20v20h20V20z"/>` +
			p(colour, 'M20 60h20v70H20z') +
			p(shade, 'M40 84h16v14H40zM40 108h16v14H40zM0 48h60v12H0z')
	);
const keys = [
	...['#f2701d #c9520a', '#4a7fd0 #355f9f', '#3aa56b #2a7d50'],
	...['#ffb347 #d98a1c', '#8a6fd1 #6a51ac', '#e0607e #b5435f']
].map((pair) => key(...(pair.split(' ') as [string, string])));
const door = svg(
	'0 0 200 320',
	p('#5b3a22', 'M0 0h200v320H0z') +
		p('#a8713f', 'M20 20h160v300H20z') +
		p('#8c5a30', 'M20 100h160v12H20zM20 200h160v12H20zM94 20h12v300H94z') +
		p('#bfe0ee', 'M40 40h40v40H40zM120 40h40v40h-40z') +
		p('#ffc46b', 'M146 150h20v26h-20z')
);
await scene(post('one-account'), {
	...size,
	content:
		keys
			.map((each, n) => put(`left:${90 + n * 108}px;top:${[96, 60, 84, 60, 96, 72][n]}px;width:58px`, each))
			.join('') +
		put('right:120px;bottom:60px;width:230px', door) +
		put('left:250px;bottom:40px;width:270px', cut.lost!)
});
/** A sign with what projects can say of themselves. */
const sign = svg(
	'0 0 300 260',
	p('#6b4526', 'M136 150h28v110h-28z') +
		p('#8c5a30', 'M0 0h300v170H0z') +
		p('#a8713f', 'M12 12h276v146H12z') +
		p('#fffaf5', 'M34 34h110v30H34zM34 106h70v30H34z') +
		p('#f2701d', 'M156 34h70v30h-70z') +
		p('#3aa56b', 'M34 70h84v30H34z') +
		p('#4a7fd0', 'M130 70h120v30H130z') +
		p('#ffc46b', 'M116 106h96v30h-96z')
);
await scene(post('organizations-and-tags'), {
	...{ ...size, season: 'autumn' },
	content:
		put('left:90px;top:56px;width:96px', sun()) +
		put('left:70px;bottom:56px;width:300px', sign) +
		put('left:415px;bottom:130px;width:180px', cut.snow!) +
		put('right:80px;bottom:130px;width:180px', cut.spring!) +
		put('left:625px;bottom:30px;width:270px', cut.autumn!)
});

// ---- For printing
/** Placed on a sheet: the drawing `w` wide with its corner at x, y. */
function place(drawing: string, x: number, y: number, w: number, edge = 0) {
	const [bx, by, bw] = shape(drawing) as [number, number, number, number];
	const inside = drawing.replace(/^\s*<svg[^>]*>|<\/svg>\s*$/g, '');
	const k = w / bw;
	const g = `translate(${x - bx * k} ${y - by * k}) scale(${k})`;
	// The white edge a sticker is cut along.
	const filter = `<filter id="edge${edges}" x="-20%" y="-20%" width="140%" height="140%"><feMorphology operator="dilate" radius="${edge / k}"/><feColorMatrix values="0 0 0 0 1 0 0 0 0 1 0 0 0 0 1 0 0 0 9 0" result="w"/><feMerge><feMergeNode in="w"/><feMergeNode in="SourceGraphic"/></feMerge></filter>`;
	return edge
		? `${filter}<g transform="${g}" filter="url(#edge${edges++})">${inside}</g>`
		: `<g transform="${g}">${inside}</g>`;
}
const logoTile = svg(
	'0 0 860 220',
	`<rect width="860" height="220" rx="60" fill="${NIGHT}"/>${place(lockup(DAY), 40, 38, 780)}`
);
const stickers = [
	place(svg('0 0 64 64', mark), 110, 90, 430, 18),
	place(crate, 760, 80, 430, 18),
	place(cut.hello!, 1330, 90, 400, 18),
	place(cut.lost!, 1790, 90, 360, 18),
	place(cut.snow!, 110, 680, 340, 18),
	place(cut.lunar!, 560, 780, 340, 18),
	place(cut.spring!, 1010, 780, 340, 18),
	place(cut.autumn!, 1460, 780, 340, 18),
	place(cut.empty!, 1850, 720, 320, 18),
	place(logoTile, 700, 1450, 860, 18)
];
await both('merch/stickers', svg('0 0 2240 1720', stickers.join('')), 2240);
const shirt = (back: string) =>
	svg('0 0 1000 1100', place(crate, 240, 10, 520) + place(lockup(back), 90, 830, 820));
await both('merch/shirt-print-for-light', shirt(NIGHT), 3000);
await both('merch/shirt-print-for-dark', shirt(DAY), 3000);

const tee = (cloth: string, fold: string) =>
	p(cloth, 'M150 40 260 0C290 50 410 50 440 0L550 40 690 190 590 290 540 240V760H160V240L110 290 10 190Z') +
	p(
		fold,
		'M160 240 180 330V760H160ZM540 240 520 330V760H540ZM260 0C290 50 410 50 440 0L456 6C420 74 280 74 244 6Z'
	);
const mug =
	`<path fill="none" stroke="#dfe6ea" stroke-width="44" d="M400 110H450C530 110 530 310 450 310H400"/>` +
	p('#ffffff', 'M0 0H420V400C420 430 400 450 370 450H50C20 450 0 430 0 400Z') +
	p('#e6edf0', 'M350 0H420V400C420 430 400 450 370 450H330C350 430 350 420 350 400Z');
const bag =
	`<path fill="none" stroke="#c9b48f" stroke-width="22" d="M130 60V-70C130 -170 330 -170 330 -70V60"/>` +
	p('#ecdcbf', 'M0 40H460L490 600H-30Z') +
	p('#dbc8a4', 'M420 40H460L490 600H440Z');
await scene(out('merch/preview.png'), {
	...{ width: 1600, height: 900, ground: 0.42 },
	content: `<svg class="abs" style="inset:0;width:100%;height:100%" viewBox="0 0 1600 900">
		<g transform="translate(70 80) scale(.8)">${tee('#1f2b36', '#17212a')}${place(shirt(DAY), 205, 170, 290)}</g>
		<g transform="translate(600 130) scale(.8)">${tee('#fffaf5', '#e9e1d6')}${place(svg('0 0 64 64', mark), 235, 190, 230)}</g>
		<g transform="translate(1180 300) scale(.72)">${bag}${place(cut.hello!, 90, 130, 280)}</g>
		<g transform="translate(450 610) scale(.52)">${mug}${place(stacked(NIGHT), 40, 60, 310)}</g>
		${place(crate, 1010, 640, 150, 9)}${place(svg('0 0 64 64', mark), 780, 720, 120, 8)}</svg>`
});

await browser.close();
await server.close();
