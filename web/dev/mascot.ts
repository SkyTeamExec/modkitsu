// Draws the pictures of the mascot from its models: `bun run mascot <folder with none.glb, snow.glb, ...>`.
// The models are 40 MB each and are not in here. Needs Edge or Chrome with a graphics card.
// `--sheet <file.png>` draws small pictures of everything into one file instead, to look at.
import { chromium } from '@playwright/test';
import { mkdir, readdir, stat } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import type { Shape } from './mascot-scene.ts';

const SHAPES: Record<string, Shape> = {
	none: { back: -0.09, middle: 0.07 },
	snow: { back: -0.1, middle: 0.07 },
	lunar: { back: -0.1, middle: 0.07 },
	spring: { back: -0.1, middle: 0.07 },
	autumn: { back: -0.1, middle: 0.07 },
	summer: { back: -0.1, middle: 0.07 },
	halloween: { back: -0.1, middle: 0.07 },
	newyear: { back: -0.1, middle: 0.07 },
	ramadan: { back: -0.1, middle: 0.07 },
	earth: { back: -0.1, middle: 0.07 },
	minecraft: { back: -0.1, middle: 0.07 },
	anniversary: { back: -0.1, middle: 0.07 }
};
const args = process.argv.slice(2);
const option = (name: string) => {
	const at = args.indexOf(name);
	return at < 0 ? undefined : args.splice(at, 2)[1];
};
const sheet = option('--sheet');
const only = option('--only')?.split(',');
const paint = option('--paint') === 'yes';
const folder = resolve(args[0] ?? '');
const out = resolve(import.meta.dir, '../src/lib/fox/pictures');

const built = await Bun.build({ entrypoints: [join(import.meta.dir, 'mascot-page.ts')], target: 'browser' });
if (!built.success) throw new AggregateError(built.logs);
const script = await built.outputs[0]!.text();
const server = Bun.serve({
	port: 0,
	hostname: '127.0.0.1',
	fetch(request) {
		const path = new URL(request.url).pathname;
		if (path === '/')
			return new Response('<!doctype html><script type="module" src="/page.js"></script>', {
				headers: { 'content-type': 'text/html' }
			});
		if (path === '/page.js') return new Response(script, { headers: { 'content-type': 'text/javascript' } });
		const season = path.slice(1, -4);
		return season in SHAPES
			? new Response(Bun.file(join(folder, `${season}.glb`)))
			: new Response(null, { status: 404 });
	}
});
const browser = await chromium.launch({
	channel: 'msedge',
	args: ['--ignore-gpu-blocklist', '--enable-gpu']
});
try {
	const page = await browser.newPage();
	page.on('pageerror', (e) => console.error(e));
	await page.goto(server.url.href);
	await page.waitForFunction(() => 'draw' in window);
	const decode = (url: string) => Buffer.from(url.slice(url.indexOf(',') + 1), 'base64');
	const seasons = Object.entries(SHAPES).filter(([name]) => !only || only.includes(name));
	for (const [season, shape] of seasons) {
		const made = await page.evaluate(
			([season, shape, small, paint]) => window.draw(season, shape, small, paint),
			[season, shape, !!sheet, paint] as const
		);
		if (sheet) await Bun.write(sheet.replace('.png', `-${season}.png`), decode(made.sheet!));
		else {
			await mkdir(join(out, season), { recursive: true });
			for (const [name, url] of Object.entries(made))
				await Bun.write(
					name.startsWith('print/')
						? join(import.meta.dir, `../../brand/mascot/${name.slice(6)}.webp`)
						: join(out, season, `${name}.webp`),
					decode(url)
				);
			const sizes = await Promise.all(
				(await readdir(join(out, season))).map(async (f) => (await stat(join(out, season, f))).size)
			);
			console.log(season, Math.round(sizes.reduce((a, b) => a + b, 0) / 1024), 'KB');
		}
	}
} finally {
	await browser.close();
	await server.stop(true);
}
