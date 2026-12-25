import adapter from '@sveltejs/adapter-node';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	// A font inlined as data: would be refused by the content security policy.
	build: {
		assetsInlineLimit: 0,
		// GSAP's licence does not allow its notice to be removed.
		rolldownOptions: { output: { comments: { legal: true } } }
	},
	plugins: [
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
					'script-src': ['self'],
					'style-src': ['self'],
					// The one style attribute SvelteKit sets itself, on its page announcer.
					'style-src-attr': ['unsafe-hashes', 'sha256-S8qMpvofolR8Mpjy4kQvEm7m1q8clzU4dfDH0AmvZjo='],
					'img-src': ['self'],
					'font-src': ['self'],
					'connect-src': ['self'],
					'manifest-src': ['self'],
					'form-action': ['self'],
					'base-uri': ['none'],
					'frame-ancestors': ['none']
				}
			}
		})
	]
});
