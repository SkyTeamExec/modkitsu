import { fileURLToPath } from 'node:url';
import adapter from '@sveltejs/adapter-node';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig, loadEnv, type Plugin } from 'vite';

/** Sample data in place of the services, for `bun run dev` without a .env (dev/mock.ts). */
async function sampleData(mode: string): Promise<Plugin | undefined> {
	// Vite runs this file again when it or .env changes.
	const before = globalThis as { stopSampleData?: () => void };
	before.stopSampleData?.();
	delete before.stopSampleData;
	if (loadEnv(mode, process.cwd(), 'IDENTITY_URL').IDENTITY_URL) return;

	const { reset, start } = await import('./dev/mock.ts');
	const { origin, stop } = await start();
	const services = ['IDENTITY', 'CATALOG', 'SEARCH', 'FILE', 'MODERATION', 'COMMUNITY', 'NOTIFICATION'];
	const env = {
		...Object.fromEntries(
			[...services, 'ANALYTICS', 'REVENUE', 'FLEET', 'IMAGES', 'UPLOADS'].map((name) => [
				`${name}_URL`,
				origin
			])
		),
		IMGPROXY_KEY: '00'.repeat(16),
		IMGPROXY_SALT: '00'.repeat(16),
		INGEST_TOKEN: 'sample-data-needs-no-token'
	};
	Object.assign(process.env, env);
	before.stopSampleData = () => {
		stop();
		for (const name of Object.keys(env)) delete process.env[name];
	};
	return {
		name: 'sample-data',
		config: () => ({ server: { proxy: { '/v1': { target: origin, ws: true } } } }),
		configureServer(server) {
			server.config.logger.info('  Sample data: no .env found. Sign in as anyone; Ctrl+F5 starts over.');
			server.middlewares.use((req, _, next) => {
				// What a browser sends for a hard refresh; an ordinary one says max-age=0.
				const hard = req.headers['cache-control'] === 'no-cache';
				if (hard && req.method === 'GET' && req.headers['sec-fetch-dest'] === 'document') reset();
				next();
			});
		}
	};
}

export default defineConfig(async ({ command, mode, isPreview }) => ({
	// A font inlined as data: would be refused by the content security policy.
	build: {
		assetsInlineLimit: 0,
		// GSAP's licence does not allow its notice to be removed.
		rolldownOptions: { output: { comments: { legal: true } } }
	},
	// The launcher has its own copy of the flags: launcher/ui/vite.config.ts.
	resolve: {
		alias: { '#flags': fileURLToPath(new URL('node_modules/country-flag-icons/3x2', import.meta.url)) }
	},
	plugins: [
		command === 'serve' && !isPreview && (await sampleData(mode)),
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) => (filename.split(/[/\\]/).includes('node_modules') ? undefined : true)
			},
			adapter: adapter(),
			// Each small style sheet would hold up the first paint for a request of its own.
			inlineStyleThreshold: 4096,
			csp: {
				mode: 'nonce',
				// hooks.server.ts adds the origins of images and uploads, which are only known at run time.
				directives: {
					'default-src': ['none'],
					// Tag Manager and where its tags report, on the public site (lib/gtm.ts).
					'script-src': ['self', 'https://www.googletagmanager.com'],
					'style-src': ['self'],
					// The one style attribute SvelteKit sets itself, on its page announcer.
					'style-src-attr': ['unsafe-hashes', 'sha256-S8qMpvofolR8Mpjy4kQvEm7m1q8clzU4dfDH0AmvZjo='],
					// blob: is a picture a person chose, shown to them before it is sent.
					'img-src': ['self', 'blob:', 'https://www.googletagmanager.com'],
					'font-src': ['self'],
					// The skins everybody has at first are Mojang's and come from there.
					'connect-src': [
						'self',
						'https://textures.minecraft.net',
						'https://www.googletagmanager.com',
						'https://*.google-analytics.com',
						'https://*.analytics.google.com'
					],
					'manifest-src': ['self'],
					'form-action': ['self'],
					'base-uri': ['none'],
					'frame-ancestors': ['none']
				}
			}
		})
	]
}));
