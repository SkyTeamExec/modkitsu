import AxeBuilder from '@axe-core/playwright';
import { expect, type Page } from '@playwright/test';
import { filter, menu, open, test } from './helpers.ts';

const { SLUG = '' } = process.env;
const scenes = [
	'Find mods, plugins and packs for Minecraft: Java Edition',
	'Every file is scanned first',
	'Mods stack into a modpack',
	'Open it on your server and play together'
];
const stories = ['/', '/about', '/creators'];
const scene = (page: Page, i: number) =>
	page.locator('main section', { has: page.getByRole('heading', { name: scenes[i] }) });

/** The scripts a page asked for that hold GSAP, which marks what it moves with `_gsap`. */
function gsapScripts(page: Page) {
	const scripts: Promise<string>[] = [];
	page.on('response', (response) => {
		if (response.request().resourceType() === 'script') scripts.push(response.text().catch(() => ''));
	});
	return async () => (await Promise.all(scripts)).filter((text) => text.includes('_gsap')).length;
}
/** Scrolls as a wheel does, so that anything that takes scrolling over would show. */
async function wheelTo(page: Page, y: number) {
	const from = await page.evaluate(() => scrollY);
	await page.mouse.wheel(0, y - from);
	await expect.poll(() => page.evaluate((to) => Math.abs(scrollY - to), y)).toBeLessThan(2);
}

for (const path of stories)
	test(`${path} loads GSAP once it is shown`, async ({ page }) => {
		const count = gsapScripts(page);
		await open(page, path);
		await expect.poll(count).toBeGreaterThan(0);
	});

test('no other page asks for GSAP', async ({ page }) => {
	const count = gsapScripts(page);
	for (const path of [
		'/search',
		'/search?type=modpack',
		`/projects/${SLUG}`,
		`/projects/${SLUG}/versions`,
		`/projects/${SLUG}/gallery`,
		`/projects/${SLUG}/download`,
		`/projects/${SLUG}/comments`,
		'/charts',
		'/help',
		'/signin',
		'/dashboard',
		'/moderation',
		'/legal/terms',
		'/no-such-page'
	]) {
		await open(page, path);
		await page.waitForLoadState('networkidle');
		expect(await count(), path).toBe(0);
	}
});

test('searching does not wait for the story', async ({ page }) => {
	// No script ever arrives.
	await page.route('**/*.js', () => {});
	await page.goto('/', { waitUntil: 'commit' });
	await expect(page.getByRole('main').getByLabel('Search projects')).toBeInViewport({ ratio: 1 });
	await expect(page.getByRole('link', { name: 'Explore mods' })).toBeInViewport({ ratio: 1 });
});

test('the story follows the scroll and leaves it alone', async ({ page }, info) => {
	const count = gsapScripts(page);
	await page.addInitScript(() => {
		const total = { shift: 0 };
		Object.assign(window, { total });
		new PerformanceObserver((list) => {
			for (const entry of list.getEntries() as (PerformanceEntry & { value: number })[])
				total.shift += entry.value;
		}).observe({ type: 'layout-shift', buffered: true });
	});
	await open(page, '/');
	await expect.poll(count).toBeGreaterThan(0);
	const shot = (name: string) =>
		page.screenshot({ path: `test-results/shots/${name}-${info.project.name}.png` });
	await page.mouse.move(180, 400);
	const crate = page.locator('.checked');
	await expect(crate).toHaveAttribute('transform', /./);
	const start = await crate.getAttribute('transform');
	await shot('scene-1');
	for (const i of [1, 2, 3]) {
		const middle = (e: Element) => {
			const { top, height } = e.getBoundingClientRect();
			return Math.round(top + scrollY + height / 2 - innerHeight / 2);
		};
		// Nothing holds the page: a scene is an ordinary part of it, and scrolls past like one.
		await expect(scene(page, i)).toHaveCSS('position', 'static');
		await wheelTo(page, await scene(page, i).getByRole('heading').evaluate(middle));
		await expect(page.getByRole('heading', { name: scenes[i] })).toBeInViewport();
		await shot(`scene-${i + 1}-start`);
		await wheelTo(page, await scene(page, i).locator('svg').evaluate(middle));
		await expect(scene(page, i).locator('svg')).toBeInViewport({ ratio: 0.95 });
		await shot(`scene-${i + 1}`);
		expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	}
	expect(await crate.getAttribute('transform')).not.toBe(start);
	expect(
		await page.evaluate(() => (window as unknown as { total: { shift: number } }).total.shift)
	).toBeLessThan(0.1);
	// Leaving the page and coming back starts it afresh.
	await page.getByRole('link', { name: 'About', exact: true }).click();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('A place for mods that shows its work');
	await page.goBack();
	await expect(page.getByRole('heading', { level: 1 })).toHaveText(scenes[0]!);
});

test('with reduced motion the four scenes stand still, finished', async ({ page }) => {
	const count = gsapScripts(page);
	await page.emulateMedia({ reducedMotion: 'reduce' });
	for (const path of stories) {
		await open(page, path);
		await page.waitForLoadState('networkidle');
	}
	expect(await count()).toBe(0);
	await open(page, '/');
	await readable(page);
	expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
});

/** Every scene in the flow of the page, with its words and its finished picture. */
async function readable(page: Page) {
	for (const i of scenes.keys()) {
		await expect(page.getByRole('heading', { name: scenes[i] })).toBeVisible();
		// The first one also has the icon of its search box.
		await expect(scene(page, i).locator('svg').last()).toBeVisible();
	}
	await expect(page.getByText('A clean file is marked “No known threats found”')).toBeVisible();
	await expect(page.locator('.tag')).toHaveCSS('opacity', '1');
	expect(
		await page
			.locator('main section > div')
			.evaluateAll((all) => all.map((e) => getComputedStyle(e).position))
	).not.toContain('sticky');
}

test.describe('without JavaScript', () => {
	test.use({ javaScriptEnabled: false });
	test('the whole story can be read', async ({ page }) => {
		await page.goto('/');
		await readable(page);
		for (const path of ['/about', '/creators']) {
			await page.goto(path);
			await expect(page.getByRole('main').getByRole('listitem').first()).toBeVisible();
		}
	});
});

test('the keyboard reaches every link of the story, on screen', async ({ page }) => {
	const count = gsapScripts(page);
	await open(page, '/');
	await expect.poll(count).toBeGreaterThan(0);
	await page.getByRole('main').focus();
	const links = await page.locator('main section').locator('a, button, input').count();
	for (let i = 0; i < links; i++) {
		await page.keyboard.press('Tab');
		await expect(page.locator('main :focus')).toBeInViewport();
	}
	await expect(page.getByRole('link', { name: 'Publish them on ModKitsu' })).toBeFocused();
});

test('small interactions are short, and off with reduced motion', async ({ page, viewport }) => {
	await page.addInitScript(() => {
		const moved: { what: string; ms: number }[] = [];
		Object.assign(window, { moved });
		const { animate } = Element.prototype;
		Element.prototype.animate = function (frames, options) {
			// Motion also asks an element outside the page what the browser can do.
			if (this.isConnected)
				moved.push({ what: this.localName, ms: Number((options as KeyframeAnimationOptions).duration) });
			return animate.call(this, frames, options);
		};
	});
	const moved = () =>
		page.evaluate(() => (window as unknown as { moved: { what: string; ms: number }[] }).moved.splice(0));
	const act = async () => {
		const seen: { what: string; ms: number }[] = [];
		await open(page, '/search?sort=updated');
		if (viewport!.width < 768) {
			await menu(page);
			await page.keyboard.press('Escape');
		}
		await page.getByRole('main').getByRole('button', { name: 'Search', exact: true }).click();
		await filter(page, 'Paper');
		await page.waitForURL(/loader=paper/);
		await expect(page.getByRole('main').getByRole('listitem').first()).toContainText('Paper');
		seen.push(...(await moved()));
		await open(page, `/projects/${SLUG}`);
		await page.getByRole('link', { name: 'Versions', exact: true }).click();
		await page.waitForURL(/versions$/);
		await expect(page.getByRole('link', { name: 'Versions', exact: true })).toHaveAttribute('aria-current');
		await page.getByRole('link', { name: 'Download', exact: true }).first().click();
		await page.getByRole('link', { name: 'Changes and other files' }).click();
		await page.waitForURL(/download/);
		await page.getByRole('link', { name: 'About', exact: true }).click();
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('A place for mods that shows its work');
		seen.push(...(await moved()));
		return seen;
	};
	const seen = await act();
	const kinds = new Set(seen.map(({ what }) => what));
	// Pressed links and buttons, markers that glide, the sheet.
	for (const what of ['a', 'button', 'span', ...(viewport!.width < 768 ? ['nav'] : [])])
		expect(kinds).toContain(what);
	// Pages change over with a view transition, not as an element.
	expect(kinds).not.toContain('main');
	// Results are there at once: nothing moves because of a search or its next page.
	expect(kinds).not.toContain('li');
	// A spring is given until it rests; what is seen of it is over much sooner.
	for (const { what, ms } of seen) {
		expect(ms, what).toBeGreaterThanOrEqual(150);
		expect(ms, what).toBeLessThanOrEqual(900);
	}
	await page.emulateMedia({ reducedMotion: 'reduce' });
	expect(await act()).toEqual([]);
});
