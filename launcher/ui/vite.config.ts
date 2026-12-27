import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url));

export default defineConfig({
	plugins: [svelte()],
	resolve: {
		alias: {
			// The components of web/ come from there, so that both look the same.
			'#web': at('../../web/src'),
			// What they ask of SvelteKit, which is not here.
			$app: at('src/kit')
		},
		// Installed here only, also for the files of web/.
		dedupe: ['svelte', 'motion', 'marked', 'sanitize-html']
	},
	server: {
		port: 5174,
		strictPort: true,
		fs: { allow: ['.', '../../web/src'] },
		// Only src/dev.ts asks here; the launcher itself asks from Rust.
		proxy: {
			'/v1': {
				target: process.env.SITE ?? 'https://modkitsu.my.id',
				changeOrigin: true
			}
		}
	},
	// The policy of the window refuses data: addresses.
	build: { assetsInlineLimit: 0, target: 'es2022' }
});
