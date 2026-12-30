import { expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import free from '../src/lib/skin/free.json' with { type: 'json' };
import { agree, inspectBoth, main, open, signIn, test, unique } from './helpers.ts';

test('a skin is drawn, worn, seen by others and deleted', async ({ page, browser }, info) => {
	const name = `skin-${unique()}`;
	await signIn(page, name, '/settings/skins');
	await expect(page.getByRole('radio', { name: 'Free skins' })).toBeVisible();
	await page.getByRole('button', { name: 'Draw a skin' }).click();
	const model = page.getByLabel('Your skin on a player, to paint on');
	await expect(model).toBeVisible();
	await inspectBoth(page, info, `skin-editor-${info.project.name}`);

	const undo = page.getByRole('button', { name: 'Undo', exact: true });
	await expect(undo).toBeDisabled();
	await model.scrollIntoViewIfNeeded();
	const box = (await model.boundingBox())!;
	await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.45);
	await expect(undo).toBeEnabled();
	await undo.click();
	await expect(undo).toBeDisabled();
	await page.getByRole('button', { name: 'Redo' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Forest fox');
	await page.getByRole('button', { name: 'Save', exact: true }).click();

	await expect(page.getByRole('heading', { name: 'Forest fox' })).toBeVisible();
	await page.getByRole('button', { name: 'Wear it' }).click();
	await expect(page.getByText('You wear this')).toBeVisible();
	await inspectBoth(page, info, `skins-${info.project.name}`);

	await page.getByText('Capes', { exact: true }).click();
	const capes = page.getByRole('radiogroup', { name: 'Cape', exact: true });
	const ours = capes.getByRole('radio', { name: 'ModKitsu' });
	await ours.focus();
	await page.keyboard.press('Space');
	await expect(ours).toBeChecked();
	await expect(capes.getByRole('radio')).toHaveCount(2);
	await inspectBoth(page, info, `capes-${info.project.name}`);

	const visitor = await (await browser.newContext()).newPage();
	await open(visitor, `/users/${name}`);
	await expect(visitor.getByLabel(`The skin of ${name}`)).toBeVisible();

	const { id } = await (await page.request.get(`/v1/users/${name}`)).json();
	const worn = async () => (await (await page.request.get(`/v1/users/${id}/skin`)).json()).cape;
	expect(await worn()).toMatch(/^\/v1\/users\//);
	await capes.getByText('No cape').click();
	await expect(capes.getByRole('radio', { name: 'No cape' })).toBeChecked();
	expect(await worn()).toBeUndefined();
	// To choose it again chooses the same one.
	await capes.getByText('ModKitsu').click();
	await expect(ours).toBeChecked();
	await expect(capes.getByRole('radio')).toHaveCount(2);
	expect((await (await page.request.get('/v1/me/capes')).json()).items).toHaveLength(1);

	await page.getByRole('button', { name: 'Delete Forest fox' }).click();
	await agree(page, 'Delete');
	await expect(page.getByRole('button', { name: 'Forest fox' })).toBeHidden();
	// One of the free ones becomes one's own when it is worn.
	await page.getByText('Free skins', { exact: true }).click();
	await page.getByRole('button', { name: 'Knight', exact: true }).click();
	await page.getByRole('button', { name: 'Wear it' }).click();
	await expect(page.getByText('You wear this')).toBeVisible();
	await page.getByLabel('Upload a skin').setInputFiles({
		...{ name: 'not.png', mimeType: 'image/png', buffer: Buffer.from('no picture') }
	});
	await expect(main(page).getByRole('alert')).toContainText('64 by 64');
});

test('drawing is left as it was found, and the default skins are there', async ({ page }) => {
	// What browsers do that guard against being recognised.
	await page.addInitScript(() => {
		const { prototype } = CanvasRenderingContext2D;
		const read = prototype.getImageData;
		prototype.getImageData = function (...asked) {
			const made = read.apply(this, asked);
			for (let n = 0; n < made.data.length; n += 97) made.data[n]! ^= 1;
			return made;
		};
	});
	// Mojang's own server is not asked here.
	const { png } = free.find((s) => s.name === 'Knight')!;
	await page.route('https://textures.minecraft.net/**', (route) =>
		route.fulfill({
			...{ contentType: 'image/png', body: Buffer.from(png, 'base64') },
			headers: { 'access-control-allow-origin': '*' }
		})
	);
	await signIn(page, `alex-${unique()}`, '/settings/skins');
	const picked = (name: string) => page.getByRole('button', { name, exact: true, pressed: true });
	await page.getByRole('button', { name: 'Draw a skin' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Worn fox');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await page.getByRole('button', { name: 'Wear it' }).click();
	await expect(page.getByText('You wear this')).toBeVisible();

	await page.getByText('Capes', { exact: true }).click();
	const capes = page.getByRole('radiogroup', { name: 'Cape', exact: true });
	for (const name of ['ModKitsu', 'No cape', 'ModKitsu']) {
		await capes.getByText(name).click();
		await expect(capes.getByRole('radio', { name })).toBeChecked();
	}
	await expect(capes.getByRole('radio')).toHaveCount(2);

	await page.getByText('Free skins', { exact: true }).click();
	await page.getByRole('button', { name: 'Steve Default' }).click();
	await page.getByRole('button', { name: 'Alex Default' }).click();
	await expect(page.getByText('Slim arms')).toBeVisible();
	await page.getByRole('searchbox', { name: 'Search free skins' }).fill('viking');
	await page.getByRole('button', { name: 'Viking', exact: true }).click();
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await main(page).getByRole('link', { name: 'Security' }).click();
	await expect(page).toHaveURL(/security/);
	await page.goBack();
	await expect(page.getByRole('heading', { name: 'Draw a skin' })).toBeVisible();
	await page.getByRole('button', { name: 'Cancel' }).first().click();
	await expect(page.getByRole('heading', { name: 'Viking' })).toBeVisible();
	await expect(picked('Viking')).toBeVisible();
});

test('a skin for Bedrock is saved as a file, and never worn', async ({ page }) => {
	await signIn(page, `stone-${unique()}`, '/settings/skins');
	await page.getByText('Bedrock Edition', { exact: true }).click();
	await expect(page.getByRole('radio', { name: 'Capes' })).toBeHidden();
	await page.getByRole('button', { name: 'Draw a skin' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Stone fox');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Stone fox' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Wear it' })).toBeHidden();
	const file = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Save for Bedrock' }).click();
	expect((await file).suggestedFilename()).toBe('Stone fox.png');
	// It is not one of Java's.
	await page.getByText('Java Edition', { exact: true }).click();
	await expect(page.getByRole('button', { name: 'Stone fox', exact: true })).toBeHidden();
});

test('the launcher is signed in only by who is asked, and gets a token that works', async ({
	page
}, info) => {
	const name = `play-${unique()}`;
	const verifier = 'v'.repeat(43);
	const state = 's'.repeat(43);
	const challenge = createHash('sha256').update(verifier).digest('base64url');
	const asked: URL[] = [];
	const launcher = createServer((req, res) => {
		const url = new URL(req.url!, 'http://127.0.0.1');
		if (url.pathname === '/') asked.push(url);
		res.setHeader('content-type', 'text/html').end('<!doctype html><title>Launcher</title>Done');
	});
	await new Promise<void>((done) => launcher.listen(0, '127.0.0.1', done));
	try {
		const { port } = launcher.address() as AddressInfo;
		const link = `/launcher/connect?port=${port}&state=${state}&challenge=${challenge}`;
		expect((await page.goto(link.replace(challenge, 'short')))?.status()).toBe(400);
		await signIn(page, name, link);
		await expect(page.getByRole('heading', { name: 'Sign in to the launcher?' })).toBeVisible();
		await inspectBoth(page, info, `launcher-connect-${info.project.name}`);
		await page.getByRole('main').getByRole('button', { name: 'Sign in' }).click();
		await expect.poll(() => asked.length).toBe(1);
		expect(asked[0]!.searchParams.get('state')).toBe(state);
		const code = asked[0]!.searchParams.get('code');
		const origin = new URL(info.project.use.baseURL!).origin;
		const trade = (body: object) => page.request.post(`${origin}/v1/auth/launcher/token`, { data: body });
		expect((await trade({ code, verifier: 'w'.repeat(43), system: 'Linux' })).status()).toBe(422);
		const answer = await trade({ code, verifier, system: 'Linux' });
		expect(answer.status()).toBe(201);
		const { token } = await answer.json();
		// Without the cookies of the browser.
		const me = await fetch(`${origin}/v1/me`, { headers: { authorization: `Bearer ${token}` } });
		expect((await me.json()).username).toBe(name);
		await open(page, '/settings/tokens');
		await expect(page.getByRole('heading', { name: 'ModKitsu Launcher on Linux' })).toBeVisible();
	} finally {
		launcher.close();
	}
});

test('the page about the launcher', async ({ page }, info) => {
	await open(page, '/launcher');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	await inspectBoth(page, info, `launcher-${info.project.name}`);
});

test('the launcher finds the icon of a project by its hash', async ({ request }) => {
	const icon = 'a'.repeat(128);
	const answer = await request.get(`/launcher/icon/${icon}`, { maxRedirects: 0 });
	expect(answer.status()).toBe(302);
	expect(answer.headers().location).toContain(`own:${icon}@webp`);
	expect((await request.get('/launcher/icon/short', { maxRedirects: 0 })).status()).toBe(404);
});
