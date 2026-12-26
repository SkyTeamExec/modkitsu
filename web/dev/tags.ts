// The lists as catalog begins with them (services/catalog/migrations/00006_tags.sql).
import type { components } from '../src/lib/api/schema.d.ts';

type Tag = components['schemas']['tag'];
type Types = Tag['types'];

const drawn = (path: string) =>
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="${path}"/></svg>`;
const tag = (kind: Tag['kind'], id: string, name: string, more: Partial<Tag> = {}): Tag => ({
	...{ kind, id, name, description: '', icon: '', types: [], position: 0 },
	...more
});

const loaders: [id: string, name: string, path: string, types: Types][] = [
	[
		'fabric',
		'Fabric',
		'M2.5 5.5 9 2l4.5 3v5L7 14l-4.5-3.5ZM2.5 5.5 7 9l6.5-4M7 9v5M4.7 4.3 9.2 7.6M6.9 3.2l4.5 3.1',
		['mod', 'modpack']
	],
	[
		'neoforge',
		'NeoForge',
		'M2 3h12v3l-3 2v2l2 1.5V14H3v-2.5L5 10V8L2 6ZM6 5.5h.5M9.5 5.5h.5',
		['mod', 'modpack']
	],
	['forge', 'Forge', 'M1.5 4H5v-.5h9.5V6L11 8v2.5l1.5 3h-8l1.5-3V8L1.5 5.5Z', ['mod', 'modpack']],
	['quilt', 'Quilt', 'M2.5 2.5h11v11h-11ZM8 2.5v11M2.5 8h11M4.5 4.5 6 6M10 10l1.5 1.5', ['mod', 'modpack']],
	['paper', 'Paper', 'M14 2 1.8 7l3.7 2L14 2 7.5 10l4 2.5ZM5.5 9v4.5l2-3.5', ['plugin']],
	['spigot', 'Spigot', 'M2 5h7a4 4 0 0 1 4 4v1.5h-3V9H2ZM6 5V2.5M4 2.5h4M11.5 13v1', ['plugin']],
	[
		'vanilla',
		'No loader',
		'M8 1.8 14 5v6l-6 3.2L2 11V5ZM2 5l6 3.2L14 5M8 8.2v6',
		['resourcepack', 'datapack', 'modpack']
	]
];
const themes =
	'Adventure|Building and decoration|Cursed|Economy|Equipment|Food|Game mechanics|Library|Magic|Management|Minigame|Mobs|Optimization|Social|Storage|Technology|Transportation|Utility|World generation';
const looks = 'Audio|Fonts|Interface|Models|Realistic|Simple|Themed';
const disclosures: [id: string, name: string, description: string][] = [
	[
		'ai-content',
		'Made with generative AI',
		'A good part of the code, pictures, sound or text comes from a generative model.'
	],
	[
		'data-collection',
		'Sends data',
		'Contacts a server or collects data about the player or the server it runs on.'
	],
	['paid-content', 'Paid content', 'Parts of it cost money, or it advertises something that does.'],
	[
		'advantage',
		'Advantage over others',
		'Shows or does things that other players on the same server cannot.'
	],
	['intense', 'Frightening or violent', 'Contains horror, gore or flashing pictures.'],
	['archived', 'No longer maintained', 'Its makers do not plan further versions.']
];
const versions =
	'26.1 1.21.11 1.21.10 1.21.9 1.21.8 1.21.7 1.21.6 1.21.5 1.21.4 1.21.3 1.21.2 1.21.1 1.21 1.20.6 1.20.5 1.20.4 1.20.3 1.20.2 1.20.1 1.20 1.19.4 1.19.3 1.19.2 1.19.1 1.19 1.18.2 1.18.1 1.18 1.17.1 1.17 1.16.5 1.16.4 1.16.3 1.16.2 1.16.1 1.16 1.15.2 1.15.1 1.15 1.14.4 1.14.3 1.14.2 1.14.1 1.14 1.13.2 1.13.1 1.13 1.12.2 1.12.1 1.12 1.11.2 1.10.2 1.9.4 1.8.9 1.8.8 1.8 1.7.10';

const categories = (names: string, types: Types) =>
	names
		.split('|')
		.map((name) =>
			tag('category', name.split(' and ')[0]!.toLowerCase().replaceAll(' ', '-'), name, { types })
		);

export const sampleTags = (): Tag[] => [
	...loaders.map(([id, name, path, types], position) =>
		tag('loader', id, name, { icon: drawn(path), types, position })
	),
	...versions.split(' ').map((version) => tag('game_version', version, version)),
	...categories(themes, ['mod', 'plugin', 'modpack', 'datapack']),
	...categories(looks, ['resourcepack']),
	...disclosures.map(([id, name, description], position) =>
		tag('disclosure', id, name, { description, position })
	)
];
