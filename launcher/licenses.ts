// Writes the licences of everything inside the launcher to ui/public/licenses.txt, which its settings show.
// Runs before each build, so that it always fits what is built.
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { $ } from 'bun';

type Crate = {
	name: string;
	version: string;
	license: string | null;
	source: string | null;
	manifest_path: string;
};
const here = import.meta.dir;
const about = await $`cargo metadata --format-version 1 --locked`.cwd(here).quiet().json();
const parts: { name: string; license: string; dir: string }[] = (about.packages as Crate[])
	.filter((crate) => crate.source)
	.map((crate) => ({
		name: `${crate.name} ${crate.version}`,
		license: crate.license ?? 'see below',
		dir: dirname(crate.manifest_path)
	}));

// What of npm ends up in the pages, and what that needs.
const modules = join(here, 'ui/node_modules');
const wanted = [
	...['@fontsource-variable/host-grotesk', '@tauri-apps/api', 'marked', 'motion', 'sanitize-html', 'svelte']
];
for (const name of wanted) {
	const dir = join(modules, name);
	const { version, license, dependencies } = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
	parts.push({ name: `${name} ${version}`, license, dir });
	for (const next of Object.keys(dependencies ?? {})) if (!wanted.includes(next)) wanted.push(next);
}

// Many share one text to the letter.
const texts = new Map<string, string[]>();
const none: string[] = [];
for (const { name, license, dir } of parts.sort((a, b) => a.name.localeCompare(b.name))) {
	const files = readdirSync(dir, { withFileTypes: true }).filter(
		(f) => f.isFile() && /^(licen[sc]e|copying|copyright|notice|unlicense)/i.test(f.name)
	);
	if (!files.length) none.push(`${name} (${license})`);
	for (const file of files) {
		const text = readFileSync(join(dir, file.name), 'utf8').replaceAll('\r', '').trim();
		texts.set(text, [...(texts.get(text) ?? []), `${name} (${license})`]);
	}
}
const line = '\n\n' + '-'.repeat(80) + '\n\n';
const all = [...texts].map(([text, names]) => `${names.join('\n')}\n\n${text}`);
const words = `ModKitsu Launcher is free software under the GNU AGPL 3.0. It contains the work of others:`;
const rest = none.length
	? [`Without a file of their own; the licence is the one named:\n\n${none.join('\n')}`]
	: [];
await Bun.write(join(here, 'ui/public/licenses.txt'), [words, ...all, ...rest].join(line) + '\n');
console.log(`licences of ${parts.length} parts, ${none.length} without a text`);
