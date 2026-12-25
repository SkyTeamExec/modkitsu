import { defineConfig } from '@playwright/test';

// Run through deploy/e2e/web.sh, which publishes the projects these tests read.
export default defineConfig({
	testDir: 'e2e',
	fullyParallel: true,
	// All tests share one address, and the services limit each address.
	workers: 2,
	timeout: 120_000,
	forbidOnly: !!process.env.CI,
	reporter: 'list',
	use: { baseURL: process.env.BASE_URL ?? 'http://localhost:8080', trace: 'retain-on-failure' },
	projects: [
		{ name: 'desktop', use: { viewport: { width: 1440, height: 900 } } },
		{ name: 'mobile', use: { viewport: { width: 375, height: 812 }, hasTouch: true } }
	]
});
