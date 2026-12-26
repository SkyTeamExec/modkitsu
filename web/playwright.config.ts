import { defineConfig } from '@playwright/test';

const baseURL = process.env.BASE_URL ?? 'http://localhost:8080';

// Run through deploy/e2e/web.sh, which publishes the projects these tests read.
export default defineConfig({
	testDir: 'e2e',
	fullyParallel: true,
	// All tests share one address, and the services limit each address.
	workers: 2,
	timeout: 120_000,
	forbidOnly: !!process.env.CI,
	reporter: 'list',
	use: {
		baseURL,
		trace: 'retain-on-failure',
		// The fox moves all the time and loads GSAP; its own test calls it.
		storageState: {
			cookies: [],
			origins: [{ origin: baseURL, localStorage: [{ name: 'fox', value: 'home' }] }]
		}
	},
	projects: [
		{ name: 'desktop', testIgnore: 'season.spec.ts', use: { viewport: { width: 1440, height: 900 } } },
		{
			name: 'mobile',
			testIgnore: 'season.spec.ts',
			use: { viewport: { width: 375, height: 812 }, hasTouch: true }
		},
		// A season dresses every page, so it waits until no other test looks at one.
		{
			name: 'season',
			testMatch: 'season.spec.ts',
			dependencies: ['desktop', 'mobile'],
			use: { viewport: { width: 1440, height: 900 } }
		}
	]
});
