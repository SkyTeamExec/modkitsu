import { expect, test } from 'bun:test';
import { Glob } from 'bun';
import { readFileSync } from 'node:fs';
import { above, actionOf, router } from './routes.ts';

test('an address finds its page, names before parameters', () => {
	const match = router([
		'/dashboard',
		'/dashboard/[slug]',
		'/dashboard/new',
		'/dashboard/[slug]/versions/[id]',
		'/legal/[doc=legal]'
	]);
	expect(match('/dashboard/new')).toEqual({ dir: '/dashboard/new', params: {} });
	expect(match('/dashboard/fox/')).toEqual({ dir: '/dashboard/[slug]', params: { slug: 'fox' } });
	expect(match('/dashboard/fox/versions/1%202')?.params).toEqual({ slug: 'fox', id: '1 2' });
	expect(match('/legal/terms')?.params).toEqual({ doc: 'terms' });
	for (const none of ['/', '/dashboardx', '/dashboard/fox/versions', '/legal/a/b'])
		expect(match(none)).toBeUndefined();
	expect(above('/a/[b]')).toEqual(['', '/a', '/a/[b]']);
});

test('a form names its action', () => {
	const at = (path: string) => actionOf(new URL(path, 'https://modkitsu.com'));
	expect(at('/settings?/save')).toBe('save');
	expect(at('/settings?type=mod&/save')).toBe('save');
	expect(at('/settings?type=mod')).toBe('default');
});

// Rust refuses what is not on its list, and then a page that works on the site does not open here.
test('Rust lets through what the pages ask for', () => {
	const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');
	const list = /const ALLOWED[^=]*= &\[(.*?)\n\];/s.exec(read('../../../core/src/modkitsu.rs'))![1]!;
	const known = [...list.matchAll(/\("([^"]+)", &\[([^\]]*)\]\)/g)].map(([, path, methods]) => ({
		path: new RegExp(`^${path!.replaceAll('*', '[^/]+')}$`),
		methods: methods!
	}));
	const dirs = /routes\/\{([\w,-]+)\}/.exec(read('./pages.svelte.ts'))![1];
	const web = new URL('../../../../web/src/', import.meta.url).pathname.replace(/^\/(\w:)/, '$1');
	const refused: string[] = [];
	let seen = 0;
	const all = [`routes/{${dirs}}/**/*.{ts,svelte}`, 'lib/**/*.{ts,svelte}'];
	for (const name of all.flatMap((of) => [...new Glob(of).scanSync(web)])) {
		// The API's own types, and pages the launcher has in another way.
		if (/schema\.d\.ts|\.test\.ts|settings[\\/]skins/.test(name)) continue;
		const text = readFileSync(web + name, 'utf8');
		for (const [, method, , address] of text.matchAll(
			/(?:\b(GET|POST|PUT|PATCH|DELETE)(?:'\s*,\s*|\(\s*))?(['"`])\/v1\/((?:\$\{[^}]*\}|[^'"`$?])+)/g
		)) {
			const path = address!.replace(/\$?\{[^}]*\}/g, 'x');
			// bridge.ts has ways of its own for some of these; the others are links and what the browser does.
			if (
				/^(live|admin\/.*|views|content\/(skins)?|users\/x\/.*|servers\/x\/files\/content|me\/export|versions\/x\/download|moderation\/queue)$/.test(
					path
				)
			)
				continue;
			// Another account is connected in the browser, where somebody is signed in to it.
			if (method === 'POST' && path === 'me/accounts/x') continue;
			seen++;
			if (!known.some((k) => k.path.test(path) && (!method || k.methods.includes(`"${method}"`))))
				refused.push(`${name}: ${method ?? ''} ${path}`);
		}
	}
	expect(seen).toBeGreaterThan(100);
	expect(refused).toEqual([]);
});

// A command that is missing from one of them compiles, and then fails only in the built launcher.
test('every command of Rust may be called by the page', () => {
	const read = (path: string) => readFileSync(new URL(`../../../app/${path}`, import.meta.url), 'utf8');
	const handled = /generate_handler!\[(.*?)\]/s.exec(read('src/commands.rs'))![1]!;
	const commands = [...handled.matchAll(/(\w+)\s*(?:,|$)/g)].map((m) => m[1]!).sort();
	expect(commands.length).toBeGreaterThan(30);
	const named = /commands\(&\[(.*?)\]\)/s.exec(read('build.rs'))![1]!;
	// The installer is a window of its own, with commands of its own.
	const ours = [...named.matchAll(/"(\w+)"/g)].map((m) => m[1]!).filter((c) => !c.startsWith('setup_'));
	expect(ours.sort()).toEqual(commands);
	const { permissions } = JSON.parse(read('capabilities/main.json')) as { permissions: string[] };
	const allowed = permissions.filter((p) => p.startsWith('allow-'));
	expect(allowed.map((p) => p.slice(6).replaceAll('-', '_')).sort()).toEqual(commands);
});
