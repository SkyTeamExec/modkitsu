// The lists as catalog begins with them (services/catalog/migrations/00006_tags.sql and 00013_filters.sql).
import type { components } from '../src/lib/api/schema.d.ts';

type Tag = components['schemas']['tag'];

const drawn = (path: string) =>
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><path d="${path}"/></svg>`;
const tag = (kind: Tag['kind'], id: string, name: string, more: Partial<Tag> = {}): Tag => ({
	...{ kind, id, name, heading: '', description: '', icon: '', types: [], position: 0 },
	...more
});

/** Id, name, heading, types and drawing of each. */
const loaders = `
fabric|Fabric||mod modpack|M2.5 5.5 9 2l4.5 3v5L7 14l-4.5-3.5ZM2.5 5.5 7 9l6.5-4M7 9v5M4.7 4.3 9.2 7.6M6.9 3.2l4.5 3.1
neoforge|NeoForge||mod modpack|M2 3h12v3l-3 2v2l2 1.5V14H3v-2.5L5 10V8L2 6ZM6 5.5h.5M9.5 5.5h.5
forge|Forge||mod modpack|M1.5 4H5v-.5h9.5V6L11 8v2.5l1.5 3h-8l1.5-3V8L1.5 5.5Z
quilt|Quilt||mod modpack|M2.5 2.5h11v11h-11ZM8 2.5v11M2.5 8h11M4.5 4.5 6 6M10 10l1.5 1.5
paper|Paper||plugin|M14 2 1.8 7l3.7 2L14 2 7.5 10l4 2.5ZM5.5 9v4.5l2-3.5
spigot|Spigot||plugin|M2 5h7a4 4 0 0 1 4 4v1.5h-3V9H2ZM6 5V2.5M4 2.5h4M11.5 13v1
vanilla|No loader||resourcepack datapack modpack shader|M8 1.8 14 5v6l-6 3.2L2 11V5ZM2 5l6 3.2L14 5M8 8.2v6
babric|Babric||mod|M3 3h7l3 3v7H6l-3-3ZM3 3l3 3h7M6 6v7M8.5 9.5h2
bta-babric|BTA (Babric)||mod|M3 3h7l3 3v7H6l-3-3ZM3 3l3 3h7M6 6v7M8 8l3 3M11 8l-3 3
java-agent|Java agent||mod|M3 6h8v4a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3ZM11 7h1.5a1.5 1.5 0 0 1 0 3H11M5.5 2v2M8.5 2v2
legacy-fabric|Legacy Fabric||mod|M2.5 5.5 9 2l4.5 3v5L7 14l-4.5-3.5ZM2.5 5.5 7 9l6.5-4M7 9v5
liteloader|LiteLoader||mod|M3 13.5 12.5 3C7.5 3 4.5 6 4.5 12M6.5 9.5H10
modloader|Risugami's ModLoader||mod|M2 12.5v-9l3 4 3-4v9M10.5 3.5v9H14
nilloader|NilLoader||mod|M8 2.5a4 5.5 0 1 0 0 11a4 5.5 0 1 0 0-11M12 2.5 4 13.5
ornithe|Ornithe||mod|M2 9.5 6 8l2-4.5c2.5 0 4 1.5 4 4L14 9l-2 .5c-.5 2.5-2.5 4-5 4H4.5L7 11Z
rift|Rift||mod|M9.5 1.5 5 7.5h3.5L6 14.5l6-8H8Z
bukkit|Bukkit||plugin|M3 5h10l-1.5 8.5h-7ZM3 5c0-4 10-4 10 0
folia|Folia||plugin|M3 13 8 8M3.5 12.5C2.5 6 6.5 2.5 13.5 2.5c0 7-3.5 11-10 10Z
purpur|Purpur||plugin|M8 2l5.2 3v6L8 14l-5.2-3V5ZM8 5.5l2.2 1.3v2.5L8 10.5 5.8 9.3V6.8Z
sponge|Sponge||plugin|M3 4.5h10v7.5H3ZM5.2 7h.6M8.2 9.5h.6M10.2 6.8h.6
bungeecord|BungeeCord|Platform|plugin|M3 3c5 0-1 10 4 10s1-10 6-10
geyser|Geyser extension|Platform|plugin|M4 13.5h8M6.5 13.5V8M9.5 13.5V8M3.5 6.5C3.5 4 5 2.5 8 2.5s4.5 1.5 4.5 4
velocity|Velocity|Platform|plugin|M2 5h7M2 8h4M2 11h7M9 3.5 13.5 8 9 12.5
waterfall|Waterfall|Platform|plugin|M8 2c3 3.5 4.5 5.5 4.5 7.7a4.5 4.5 0 0 1-9 0C3.5 7.5 5 5.5 8 2Z
canvas|Canvas||shader|M8 2l6 6-6 6-6-6ZM8 5l3 3-3 3-3-3Z
iris|Iris||shader|M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11M8 5.5a2.5 2.5 0 1 0 0 5a2.5 2.5 0 1 0 0-5
optifine|OptiFine||shader|M2.5 12a6 6 0 1 1 11 0M8 10.5 11 6.5`;
const categories = `
adventure|Adventure||mod plugin datapack modpack|M8 2a6 6 0 1 0 0 12A6 6 0 1 0 8 2M10.5 5.5 9 9l-3.5 1.5L7 7Z
building|Building and decoration||mod plugin datapack resourcepack|M2 4h12v8H2ZM2 8h12M8 4v4M5 8v4M11 8v4
cartoon|Cartoon||shader|M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11M5.8 6.5h.6M9.8 6.5h.6M5.5 9.5c1 1.7 4 1.7 5 0
challenging|Challenging||modpack|M8 14c-3 0-4.5-2-4.5-4.5C3.5 7 6 5.5 6.5 2c2 1 3 3 3 5 .7-.5 1-1 1-2 1.5 1.5 2 3 2 4.5C12.5 12 11 14 8 14Z
combat|Combat||modpack resourcepack|M2.5 2.5l8 8M13.5 2.5l-8 8M9 12l3-3M7 12 4 9M11 11l2.5 2.5M5 11l-2.5 2.5
cursed|Cursed||mod plugin datapack resourcepack shader|M3.5 9V6.5a4.5 4.5 0 0 1 9 0V9l-1.5 1.5v3H5v-3ZM6 7.5h.6M9.5 7.5h.6
economy|Economy||mod plugin datapack|M8 2a6 6 0 1 0 0 12A6 6 0 1 0 8 2M10 5.5H7a1.25 1.25 0 0 0 0 2.5h2a1.25 1.25 0 0 1 0 2.5H6M8 4v8
equipment|Equipment||mod plugin datapack resourcepack|M13.5 2.5h-3l-6 6M13.5 2.5v3l-6 6M4 8l4 4M5.5 10.5l-3 3
fantasy|Fantasy||shader|M8 2l1.7 4.3L14 8l-4.3 1.7L8 14l-1.7-4.3L2 8l4.3-1.7Z
food|Food||mod plugin datapack|M8 5C5 3 2.5 5 3 8.5S6 14 8 13c2 1 4.5-1 5-4.5S11 3 8 5ZM8 5c0-1.5.5-2.5 2-3
game-mechanics|Game mechanics||mod plugin datapack|M2 5h6M11 5h3M2 11h3M8 11h6M9.5 3.5v3M6.5 9.5v3
kitchen-sink|Kitchen sink||modpack|M2 8h12v2.5a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3ZM8 8V4a1.7 1.7 0 0 1 3.4 0M5 5.5V8
library|Library||mod plugin datapack|M2.5 2.5h3v11h-3ZM5.5 4.5h3v9h-3ZM9.5 3.7l2.7-.8 2.6 10-2.7.7Z
lightweight|Lightweight||modpack|M3 13.5 12.5 3C7.5 3 4.5 6 4.5 12M6.5 9.5H10
magic|Magic||mod plugin datapack modpack|M2.5 13.5 10 6M11 2v3M9.5 3.5h3M13 7.5v2M12 8.5h2M5.5 3v2M4.5 4h2
management|Management||mod plugin datapack|M2.5 3h11v4h-11ZM2.5 9h11v4h-11ZM5 5h.6M5 11h.6
minigame|Minigame||mod plugin datapack|M2.5 2.5h11v11h-11ZM5.2 5.5h.6M10.2 5.5h.6M7.7 8h.6M5.2 10.5h.6M10.2 10.5h.6
mobs|Mobs||mod plugin datapack|M3 4.5h10v8H3ZM3 4.5 4.5 2M13 4.5 11.5 2M5.7 7.5h.6M9.7 7.5h.6M6.5 10h3
modded|Modded||resourcepack|M3 5h3a1.5 1.5 0 1 1 3 0h4v3.5a1.5 1.5 0 1 0 0 2v3H3Z
multiplayer|Multiplayer||modpack|M6 3a2 2 0 1 0 0 4a2 2 0 1 0 0-4M2 13c0-5 8-5 8 0M10.5 3.3a2 2 0 0 1 0 3.5M12 9.3c1.3.6 2 1.9 2 3.7
optimization|Optimization||mod plugin datapack modpack|M9 1.5 3.5 9H8l-1 5.5L12.5 7H8Z
quests|Quests||modpack|M4 2.5h8v9a2 2 0 0 0 2 2H6a2 2 0 0 1-2-2ZM6.5 5.5h3M6.5 8h3
realistic|Realistic||resourcepack shader|M1.5 8C4 4 12 4 14.5 8c-2.5 4-10.5 4-13 0ZM8 6.2a1.8 1.8 0 1 0 0 3.6a1.8 1.8 0 1 0 0-3.6
semi-realistic|Semi-realistic||shader|M1.5 8C4 4 12 4 14.5 8M4 10.5h.6M7.7 11.5h.6M11.5 10.5h.6M8 6.2a1.8 1.8 0 1 0 0 3.6a1.8 1.8 0 1 0 0-3.6
simple|Simple||resourcepack|M8 3a5 5 0 1 0 0 10A5 5 0 1 0 8 3
social|Social||mod plugin datapack|M2.5 3h11v7.5h-6l-3 3v-3h-2Z
storage|Storage||mod plugin datapack|M2.5 5.5 4 3h8l1.5 2.5V13h-11ZM2.5 7.5h11M7 7.5v2h2v-2
technology|Technology||mod plugin datapack modpack|M4.5 4.5h7v7h-7ZM6.5 2v2.5M9.5 2v2.5M6.5 11.5V14M9.5 11.5V14M2 6.5h2.5M2 9.5h2.5M11.5 6.5H14M11.5 9.5H14
themed|Themed||resourcepack|M8 2.5a5.5 5.5 0 1 0 0 11c1.5 0 1-2 .5-2.5s0-1.5 1-1.5h2c1.5 0 2-1 2-2C13.5 4.5 11 2.5 8 2.5ZM5 7.5h.6M7.5 5h.6M10.5 6.5h.6
transportation|Transportation||mod plugin datapack|M2 4.5h12l-1.5 6h-9ZM5.5 11.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2M10.5 11.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2
tweaks|Tweaks||resourcepack|M2.5 13.5v-3l8-8 3 3-8 8ZM8.7 4.3l3 3
utility|Utility||mod plugin datapack resourcepack|M2.5 5.5h11V13h-11ZM6 5.5V3h4v2.5M2.5 9h11M8 8v2
vanilla-like|Vanilla-like||resourcepack shader|M2.5 2.5h11v11h-11ZM2.5 6h2v1.5h2V6h3v2h2V6h2
world-generation|World generation||mod plugin datapack|M1.5 13 6 5l3 5 1.5-2.5 4 5.5ZM11.5 2.5a1.2 1.2 0 1 0 0 2.4a1.2 1.2 0 1 0 0-2.4
atmosphere|Atmosphere|Feature|shader|M4.5 12a2.7 2.7 0 0 1 0-5.4 3.7 3.7 0 0 1 7-.6 3 3 0 0 1 0 6Z
audio|Audio|Feature|resourcepack|M2.5 6H5l3.5-3v10L5 10H2.5ZM11 5.5a3.5 3.5 0 0 1 0 5
blocks|Blocks|Feature|resourcepack|M5 2.5h6v5H5ZM2 7.5h6v6H2ZM8 7.5h6v6H8Z
bloom|Bloom|Feature|shader|M8 5.5a2.5 2.5 0 1 0 0 5a2.5 2.5 0 1 0 0-5M8 1.5v2M8 12.5v2M1.5 8h2M12.5 8h2M3.4 3.4l1.4 1.4M11.2 11.2l1.4 1.4M3.4 12.6l1.4-1.4M11.2 4.8l1.4-1.4
colored-lighting|Colored lighting|Feature|shader|M6 11.5C3.5 9.5 3.5 2.5 8 2.5s4.5 7 2 9ZM6.5 13.7h3
core-shaders|Core shaders|Feature|resourcepack|M5 4 2 8l3 4M11 4l3 4-3 4M9 3 7 13
entities|Entities|Feature|resourcepack|M5.5 2.5h5v4h-5ZM4 6.5h8v4H4ZM6 10.5V14M10 10.5V14
environment|Environment|Feature|resourcepack|M8 1.5 12.5 8H10l3 4H3l3-4H3.5ZM8 12v2.5
foliage|Foliage|Feature|shader|M3 13 8 8M3.5 12.5C2.5 6 6.5 2.5 13.5 2.5c0 7-3.5 11-10 10Z
fonts|Fonts|Feature|resourcepack|M3 13 7 3h2l4 10M4.5 9.5h7
interface|Interface|Feature|resourcepack|M2 3h12v10H2ZM2 6h12M5 8.5h6M5 10.7h3
items|Items|Feature|resourcepack|M3 3.5c4-1.5 8 1 9.5 8.5M3 13.5 9.5 6
locale|Languages|Feature|resourcepack|M8 2a6 6 0 1 0 0 12A6 6 0 1 0 8 2M2 8h12M8 2c-3.4 3.6-3.4 8.4 0 12M8 2c3.4 3.6 3.4 8.4 0 12
models|Models|Feature|resourcepack|M8 2l6 9-6 3-6-3ZM8 2v12
path-tracing|Path tracing|Feature|shader|M2 3l4 8 4-6 4 8M2 13h12
pbr|PBR|Feature|shader|M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11M5 7.5a3.2 3.2 0 0 1 3-2.7
reflections|Reflections|Feature|shader|M2 8h12M5 6l3-3.5L11 6ZM5 10l3 3.5 3-3.5Z
shadows|Shadows|Feature|shader|M6.5 2.5a4 4 0 1 0 0 8a4 4 0 1 0 0-8M5 13.5h9M10.5 11H13
8x-or-lower|8x or lower|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
16x|16x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
32x|32x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
48x|48x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
64x|64x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
128x|128x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
256x|256x|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
512x-or-higher|512x or higher|Resolution|resourcepack|M2.5 2.5h11v11h-11ZM6.2 2.5v11M9.8 2.5v11M2.5 6.2h11M2.5 9.8h11
potato|Runs on anything|Performance impact|shader|M5 3.5c3-2 7 0 8 3.5s-1 6.5-4.5 6.5S2 11 2.5 8 3.5 4.5 5 3.5ZM6 7h.6M9.5 6.5h.6M8 10h.6
low-impact|Low impact|Performance impact|shader|M2.5 12a6 6 0 1 1 11 0M8 10.5 4.5 8
medium-impact|Medium impact|Performance impact|shader|M2.5 12a6 6 0 1 1 11 0M8 10.5v-5
high-impact|High impact|Performance impact|shader|M2.5 12a6 6 0 1 1 11 0M8 10.5 11.5 8
screenshot|For screenshots|Performance impact|shader|M2 5h3l1-2h4l1 2h3v8H2ZM8 6.5a2.3 2.3 0 1 0 0 4.6a2.3 2.3 0 1 0 0-4.6`;
const disclosures: [id: string, name: string, description: string, path: string][] = [
	[
		'ai-content',
		'Made with generative AI',
		'A good part of the code, pictures, sound or text comes from a generative model.',
		'M6.5 2.5 7.8 6.2l3.7 1.3-3.7 1.3-1.3 3.7-1.3-3.7L1.5 7.5l3.7-1.3ZM12 10.5v4M10 12.5h4'
	],
	[
		'data-collection',
		'Sends data',
		'Contacts a server or collects data about the player or the server it runs on.',
		'M8 10.5V2.5M5 5.5l3-3 3 3M2.5 9.5v4h11v-4'
	],
	[
		'paid-content',
		'Paid content',
		'Parts of it cost money, or it advertises something that does.',
		'M8 2a6 6 0 1 0 0 12A6 6 0 1 0 8 2M10 5.5H7a1.25 1.25 0 0 0 0 2.5h2a1.25 1.25 0 0 1 0 2.5H6M8 4v8'
	],
	[
		'advantage',
		'Advantage over others',
		'Shows or does things that other players on the same server cannot.',
		'M2.5 13.5v-3h3v3ZM6.5 13.5v-6h3v6ZM10.5 13.5v-11h3v11Z'
	],
	[
		'intense',
		'Frightening or violent',
		'Contains horror, gore or flashing pictures.',
		'M8 2 14.5 13.5h-13ZM8 6.5v3.5M8 11.3v.9'
	],
	[
		'archived',
		'No longer maintained',
		'Its makers do not plan further versions.',
		'M2 3h12v3H2ZM3 6v7.5h10V6M6.5 8.8h3'
	]
];
const versions =
	'26.4.1 26.4 26.3 26.2 26.1.2 26.1.1 26.1 1.21.11 1.21.10 1.21.9 1.21.8 1.21.7 1.21.6 1.21.5 1.21.4 1.21.3 1.21.2 1.21.1 1.21 1.20.6 1.20.5 1.20.4 1.20.3 1.20.2 1.20.1 1.20 1.19.4 1.19.3 1.19.2 1.19.1 1.19 1.18.2 1.18.1 1.18 1.17.1 1.17 1.16.5 1.16.4 1.16.3 1.16.2 1.16.1 1.16 1.15.2 1.15.1 1.15 1.14.4 1.14.3 1.14.2 1.14.1 1.14 1.13.2 1.13.1 1.13 1.12.2 1.12.1 1.12 1.11.2 1.11.1 1.11 1.10.2 1.10.1 1.10 1.9.4 1.9.3 1.9.2 1.9.1 1.9 1.8.9 1.8.8 1.8.7 1.8.6 1.8.5 1.8.4 1.8.3 1.8.2 1.8.1 1.8 1.7.10 1.7.9 1.7.8 1.7.7 1.7.6 1.7.5 1.7.4 1.7.3 1.7.2 1.6.4 1.6.2 1.6.1 1.5.2 1.5.1 1.4.7 1.4.6 1.4.5 1.4.4 1.4.2 1.3.2 1.3.1 1.2.5 1.2.4 1.2.3 1.2.2 1.2.1 1.1 1.0 b1.7.3';

const listed = (kind: Tag['kind'], table: string) =>
	table
		.trim()
		.split('\n')
		.map((line, position) => {
			const [id, name, heading, types, path] = line.split('|') as [string, string, string, string, string];
			return tag(kind, id, name, {
				...{ heading, icon: drawn(path), position },
				types: types.split(' ') as Tag['types']
			});
		});

export const sampleTags = (): Tag[] => [
	...listed('loader', loaders),
	...versions.split(' ').map((version) => tag('game_version', version, version)),
	...listed('category', categories),
	...disclosures.map(([id, name, description, path], position) =>
		tag('disclosure', id, name, { description, icon: drawn(path), position })
	)
];
