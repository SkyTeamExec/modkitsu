import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig, type Plugin } from 'vite';

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** An account with projects, collections and all that for `bun run dev`: the pretended API of web/, asked as
 * Rust would ask the real one. `/sample/session?as=player` signs in as somebody else, `kitsune.mfa` needs a
 * code, which is any but 000000, and nobody signs out. */
const sample = (): Plugin => ({
	name: 'sample-data',
	apply: 'serve',
	async configureServer(server) {
		const { handle } = await import('../../web/dev/mock.ts');
		let session = 'kitsune';
		server.middlewares.use(async (req, res, next) => {
			const url = new URL(req.url!, `http://${req.headers.host}`);
			if (url.pathname === '/sample/session') {
				session = url.searchParams.get('as') ?? '';
				return void res.end();
			}
			const icon = /^\/launcher\/icon\/([0-9a-f]{128})$/.exec(url.pathname)?.[1];
			if (icon) url.pathname = `/x/rs:fill:96:96/plain/own:${icon}@webp`;
			else if (url.pathname.startsWith('/sample/')) url.pathname = url.pathname.slice('/sample'.length);
			else if (!/^\/v1\/users\/[^/]+\/(avatar|skins)/.test(url.pathname)) return next();
			const parts: Uint8Array[] = [];
			for await (const part of req) parts.push(part);
			const answer = await handle(
				new Request(url, {
					method: req.method,
					headers: {
						'content-type': req.headers['content-type'] ?? '',
						cookie: `__Host-session=${session}`
					},
					...(parts.length && { body: Buffer.concat(parts) })
				})
			);
			session = /^__Host-session=([^;]*)/.exec(answer.headers.get('set-cookie') ?? '')?.[1] ?? session;
			res.writeHead(answer.status, { 'content-type': answer.headers.get('content-type') ?? '' });
			res.end(Buffer.from(await answer.arrayBuffer()));
		});
	}
});

export default defineConfig({
	plugins: [svelte(), sample()],
	resolve: {
		alias: {
			// What the pages of web/ ask of their server, which here is Rust. These go before the rest.
			'#lib/server/images.ts': at('src/kit/images.ts'),
			'#lib/poll.ts': at('src/kit/poll.ts'),
			'#lib/put.ts': at('src/kit/put.ts'),
			'#lib/components/Join.svelte': at('src/Join.svelte'),
			'#lib/components/Play.svelte': at('src/Play.svelte'),
			'#flags': at('node_modules/country-flag-icons/3x2'),
			// The components of web/ come from there, so that both look the same.
			'#web': at('../../web/src'),
			// What they ask of SvelteKit, which is not here.
			$app: at('src/kit'),
			'@sveltejs/kit': at('src/kit/kit.ts')
		},
		// Installed here only, also for the files of web/.
		dedupe: ['svelte', 'gsap', 'motion', 'marked', 'sanitize-html', 'openapi-fetch', 'uqr']
	},
	server: {
		port: 5174,
		strictPort: true,
		fs: { allow: ['.', '../../web/src', '../../LICENSE'] },
		// Only src/dev.ts asks here; the launcher itself asks from Rust.
		proxy: {
			'/v1': {
				target: process.env.SITE ?? 'https://modkitsu.com',
				changeOrigin: true
			}
		}
	},
	// The policy of the window refuses data: addresses, but for pictures.
	build: { assetsInlineLimit: 0, target: 'es2022' }
});
