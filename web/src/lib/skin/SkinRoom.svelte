<script lang="ts" module>
	export type Edition = 'java' | 'bedrock';
	export type Kept = {
		id: string;
		name: string;
		slim: boolean;
		edition: Edition;
		active: boolean;
		url: string;
	};
	type KeptCape = Omit<Kept, 'slim' | 'edition'>;
	/** Where skins are kept: the site asks its API, the launcher its core. */
	export type Store = {
		list: () => Promise<Kept[]>;
		picture: (skin: Kept) => Promise<Blob>;
		add: (name: string, slim: boolean, png: Blob, edition: Edition) => Promise<unknown>;
		wear: (skin: Kept, png: Blob) => Promise<unknown>;
		remove: (id: string) => Promise<unknown>;
		/** A picture of Mojang's, for the skins everybody has. */
		classic: (url: string) => Promise<Blob>;
		/** Where the site is, for links to give away; the page's own if not said. */
		site?: string;
		/** An address to download a skin from, where there is one. */
		link?: (skin: Kept) => string;
		/** Saves the picture where the person says, in a program that cannot download. */
		save?: (name: string, png: Blob) => Promise<unknown>;
		/** The skin of a player of Java Edition, as Mojang has it. */
		player: (name: string) => Promise<{ name: string; slim: boolean; png: Blob }>;
		capes: {
			list: () => Promise<KeptCape[]>;
			picture: (cape: KeptCape) => Promise<Blob>;
			add: (name: string, png: Blob) => Promise<unknown>;
			/** null: none any more. */
			wear: (id: string | null) => Promise<unknown>;
			remove: (id: string) => Promise<unknown>;
		};
	};
	/** What the account of Minecraft that plays wears, as Mojang has it. */
	export type Game = { name: string; url: string; slim: boolean };
	type Draft = { from: string; name: string; slim: boolean; edition: Edition; pixels: Pixels };
	/** Whoever goes to another page while drawing finds it again. */
	let left: Draft | undefined;
	/** And looks at the same skin, as long as it is the same person. */
	let last = {
		owner: '',
		id: '',
		edition: 'java' as Edition,
		tab: 'mine' as 'mine' | 'free' | 'public' | 'capes'
	};
</script>

<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { toast } from '#lib/toast.svelte.ts';
	import Capes, { GIVEN, type Cape } from './Capes.svelte';
	import PublicSkins, { type Public } from './PublicSkins.svelte';
	import { CLASSICS } from './classics.ts';
	import { png, read, readCape } from './picture.ts';
	import { alike, fox, foxCape, isSlim, type Pixels } from './skin.ts';
	import Loading from '#lib/components/Loading.svelte';
	import SkinEditor from './SkinEditor.svelte';
	import SkinSnap from './SkinSnap.svelte';
	import SkinView from './SkinView.svelte';
	import { MOTIONS, type Motion } from './poses.ts';
	// `level` 2 is for a page that has its heading already.
	// `locked` stands where the buttons would be, for whoever may only look.
	// `seen` says where capes can be seen.
	type Props = {
		store: Store;
		worn: string;
		seen: string;
		level?: 1 | 2;
		locked?: Snippet;
		/** Whose skins these are. */
		owner?: string;
		game?: Game | undefined;
	};
	let { store, worn, seen, level = 1, locked, owner = '', game }: Props = $props();

	/** `by` made one that everybody may have. */
	type Shown = Kept & { pixels: Pixels; by?: string };
	let skins = $state.raw<Shown[]>();
	let classics: Promise<Shown[]> | undefined;
	let free: Promise<Shown[]> | undefined;
	const isClassic = ({ id }: { id: string }) => id.startsWith('classic ');
	let wanted = $state('');
	const same = untrack(() => last.owner === owner);
	let edition = $state<Edition>(same ? last.edition : 'java');
	let tab = $state(same ? last.tab : 'mine');
	let chosen = $state(same ? last.id : '');
	// The picture of what the account wears. Without it the rest is still there.
	let account = $state.raw<Shown>();
	$effect(() => {
		const now = game;
		if (!now?.url) return void (account = undefined);
		store.classic(now.url).then(
			async (picture) => {
				const pixels = await read(picture);
				account = {
					...{ id: 'game', name: now.name, slim: now.slim, url: '' },
					edition: 'java',
					active: true,
					pixels
				};
			},
			(cause) => console.warn('skin of the account', cause)
		);
	});
	const sameAs = (a: Shown, b: Shown) => a.slim === b.slim && alike(a.pixels, b.pixels);
	/** In the game if an account of it plays here, else on ModKitsu. */
	const isWorn = (s: Shown) =>
		s.edition === 'java' && (account ? !isClassic(s) && sameAs(s, account) : s.active && !isClassic(s));
	let mine = $derived.by(() => {
		const own = skins?.filter((s) => !isClassic(s) && s.edition === edition) ?? [];
		return account && edition === 'java' && !own.some((s) => sameAs(s, account!)) ? [account, ...own] : own;
	});
	let gifts = $derived(skins?.filter(isClassic) ?? []);
	let found = $derived.by(() => {
		const words = wanted.trim().toLowerCase();
		return words ? gifts.filter((s) => `${s.name} ${s.by ?? ''}`.toLowerCase().includes(words)) : gifts;
	});
	let listed = $state.raw<Public[]>([]);
	/** What MineSkin has is for Java, and everybody's like the free ones. */
	let offered = $derived(listed.map((s): Shown => ({ ...s, url: '', edition: 'java', active: false })));
	let shown = $derived.by(() => {
		const one = [...mine, ...gifts, ...offered].find((s) => s.id === chosen);
		return one ?? mine.find(isWorn) ?? mine[0] ?? gifts[0];
	});
	let capes = $state.raw<Cape[]>([]);
	let cape = $derived(capes.find((c) => c.active));
	/** The one everybody can have, once it is kept with one's own. */
	let ours: string | undefined;
	let problem = $state('');
	let busy = $state(false);
	let deleting = $state(false);
	let doomed = $state.raw({ name: '', remove: () => {} });
	function ask(name: string, remove: () => unknown) {
		doomed = { name, remove };
		deleting = true;
	}
	let editing = $state.raw(left);
	let draft: Draft | undefined;
	$effect(() => () => {
		left = editing && draft;
		last = { owner, id: chosen, edition, tab };
	});
	let input = $state<HTMLInputElement>()!;
	let player = $state<SkinView>();
	/** The window in which the player moves. */
	let trying = $state(false);
	let motion = $state<Motion>('walk');
	function animate() {
		// Whoever asked for less motion starts with a still one, and chooses.
		motion = matchMedia('(prefers-reduced-motion: reduce)').matches ? 'stand' : 'walk';
		trying = true;
	}

	/** The address of the page that shows a kept skin to anybody; only those have one. */
	function shared(skin: Shown) {
		const [, user, id] = /\/v1\/users\/([0-9a-f-]+)\/skins\/([0-9a-f-]+)$/.exec(skin.url) ?? [];
		return id && `${store.site ?? location.origin}/skins/${user}/${id}?name=${encodeURIComponent(skin.name)}`;
	}

	async function load() {
		// They never change under one id, so each is only fetched once.
		const known = new Map(skins?.map((s) => [s.id, s.pixels]));
		// Without these the others are still worth showing.
		classics ??= Promise.all(
			CLASSICS.map(async ({ name, slim, url }) => {
				const pixels = await read(await store.classic(url));
				return {
					...{ id: `classic ${name}`, name, slim, url: '' },
					edition: 'java' as const,
					active: false,
					pixels
				};
			})
		).catch(() => ((classics = undefined), []));
		// In the public domain (CC0), by people of the Luanti skin database.
		free ??= import('./free.json')
			.then(({ default: all }) =>
				Promise.all(
					all.map(async ({ id, name, by, png }) => {
						const pixels = await read(new Blob([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))]));
						const slim = isSlim(pixels);
						return {
							...{ id: `classic ${id}`, name, by, slim, url: '' },
							edition: 'java' as const,
							active: false,
							pixels
						};
					})
				)
			)
			.catch(() => ((free = undefined), []));
		const [all, ...given] = await Promise.all([store.list(), classics, free]);
		const own = await Promise.all(
			all.map(async (s) => ({ ...s, pixels: known.get(s.id) ?? (await read(await store.picture(s))) }))
		);
		skins = [...own, ...given.flat()];
	}
	// Somewhere else one was added, or another is worn. What fails here is seen at the next visit.
	const again = () =>
		Promise.all([load(), !locked && loadCapes()]).catch((cause) => console.warn('skins', cause));
	async function loadCapes() {
		const known = new Map(capes.map((c) => [c.id, c.pixels]));
		const mine = await Promise.all(
			(await store.capes.list()).map(async (c) => ({
				...c,
				pixels: known.get(c.id) ?? (await readCape(await store.capes.picture(c)))
			}))
		);
		const pixels = foxCape();
		// However often it is kept, there is one of it to choose.
		const same = mine.filter((c) => alike(c.pixels, pixels));
		const worn = same.find((c) => c.active);
		ours = (worn ?? same[0])?.id;
		capes = [
			{ id: GIVEN, name: 'ModKitsu', active: !!worn, pixels },
			...mine.filter((c) => !same.includes(c))
		];
	}
	const wearCape = (next: Cape | null) =>
		act(async () => {
			let id = next?.id ?? null;
			if (next?.id === GIVEN) {
				if (!ours) {
					await store.capes.add(next.name, await png(next.pixels));
					await loadCapes();
				}
				if (!ours) throw new Error('That did not work. Try again.');
				id = ours;
			}
			await store.capes.wear(id);
			await loadCapes();
			if (next) player?.behind();
			toast(next ? 'You wear the cape now' : 'You wear no cape now');
		});
	const removeCape = (id: string) =>
		act(async () => {
			await store.capes.remove(id);
			await loadCapes();
			toast('Cape deleted');
		});
	async function act(what: () => Promise<unknown>) {
		if (busy) return false;
		busy = true;
		problem = '';
		try {
			await what();
			return true;
		} catch (cause) {
			problem = (cause instanceof Error ? cause.message : String(cause)) || 'That did not work. Try again.';
			return false;
		} finally {
			busy = false;
		}
	}
	// Once: what it reads is what it changes.
	$effect(() =>
		untrack(
			() =>
				void act(async () => {
					await load();
					if (!locked) await loadCapes();
				})
		)
	);
	$effect(() => {
		window.addEventListener('news', again);
		return () => window.removeEventListener('news', again);
	});

	/** Adds one and looks at it. */
	async function add(name: string, slim: boolean, pixels: Pixels, into: Edition = edition) {
		const old = new Set(skins?.map((s) => s.id));
		await store.add(name, slim, await png(pixels), into);
		await load();
		const added = skins!.find((s) => !old.has(s.id));
		if (added) [chosen, edition, tab] = [added.id, into, 'mine'];
		return added;
	}
	const wear = (skin: Shown) =>
		act(async () => {
			const kept = (s: Shown) => !isClassic(s) && s.edition === 'java' && sameAs(s, skin);
			// One that everybody has, or the account only, becomes one's own first, but only once.
			const own =
				isClassic(skin) || skin === account
					? (skins!.find(kept) ?? (await add(skin.name, skin.slim, skin.pixels, 'java')))
					: skin;
			if (!own) throw new Error('That did not work. Try again.');
			await store.wear(own, await png(own.pixels));
			[chosen, tab] = [own.id, 'mine'];
			await load();
			toast(worn);
		});
	/** Bedrock takes no skin from outside: the person imports the file in the game. */
	const save = (skin: Shown) =>
		act(async () => {
			const picture = await png(skin.pixels);
			if (store.save) return void (await store.save(skin.name, picture));
			const url = URL.createObjectURL(picture);
			Object.assign(document.createElement('a'), { href: url, download: `${skin.name}.png` }).click();
			URL.revokeObjectURL(url);
		});
	const copy = (skin: Shown, into: Edition) =>
		act(async () => {
			await add(skin.name, skin.slim, skin.pixels, into);
			toast('Skin copied');
		});
	const upload = () =>
		act(async () => {
			const [file] = input.files ?? [];
			if (!file) return;
			try {
				const pixels = await read(file);
				await add(file.name.replace(/\.png$/i, '').slice(0, 64) || 'My skin', isSlim(pixels), pixels);
				toast('Skin added');
			} finally {
				input.value = '';
			}
		});
	let asking = $state(false);
	let playerName = $state('');
	async function fetchPlayer(e: SubmitEvent) {
		e.preventDefault();
		const done = await act(async () => {
			const got = await store.player(playerName.trim());
			await add(got.name, got.slim, await read(got.png));
		});
		if (!done) return;
		asking = false;
		playerName = '';
		toast('Skin added');
	}
	async function keepDrawing(made: { name: string; slim: boolean; pixels: Pixels }, asCopy: boolean) {
		const old = asCopy ? undefined : skins?.find((s) => s.id === editing?.from && !isClassic(s));
		const into = editing!.edition;
		const done = await act(async () => {
			const added = await add(made.name, made.slim, made.pixels, into);
			// The new one first, so that nothing is lost if this stops halfway.
			if (old && added) {
				if (old.active) await store.wear(added, await png(added.pixels));
				await store.remove(old.id);
				await load();
			}
		});
		if (!done) return;
		editing = undefined;
		toast('Skin saved');
	}
	const remove = (id: string) =>
		act(async () => {
			await store.remove(id);
			await load();
			toast('Skin deleted');
		});
</script>

{#snippet skinCards(items: Shown[], picked: string)}
	{#each items as s (s.id)}
		<li>
			<button type="button" class="card" aria-pressed={s.id === picked} onclick={() => (chosen = s.id)}>
				<SkinSnap pixels={s.pixels} slim={s.slim} />
				<span>{s.name}</span>
				{#if isWorn(s)}<small class="on">Worn</small>
				{:else if s === account}<small class="muted">In the game</small>
				{:else if isClassic(s) && s.by === undefined}<small class="muted">Default</small>{/if}
			</button>
		</li>
	{/each}
{/snippet}

{#if editing}
	<SkinEditor
		start={editing}
		existing={!!editing.from && !isClassic({ id: editing.from })}
		{level}
		{busy}
		{problem}
		onsave={keepDrawing}
		ondraft={(made) => (draft = { ...made, from: editing!.from, edition: editing!.edition })}
		onclose={() => ((editing = undefined), (problem = ''))}
	/>
{:else}
	<div class="stack">
		<input
			class="visually-hidden"
			type="file"
			accept="image/png"
			tabindex="-1"
			aria-label="Upload a skin"
			bind:this={input}
			onchange={upload}
		/>
		<header class="row">
			<svelte:element this={`h${level}`} class="title">Skins</svelte:element>
			<div class="picks" role="radiogroup" aria-label="Edition">
				{#each [['java', 'Java Edition'], ['bedrock', 'Bedrock Edition']] as const as [value, name] (value)}
					<label>
						<input
							type="radio"
							name="skin-edition"
							checked={edition === value}
							onchange={() => {
								edition = value;
								chosen = '';
								if (tab === 'capes') tab = 'mine';
							}}
						/>{name}
					</label>
				{/each}
			</div>
		</header>
		{#if locked}{@render locked()}{/if}
		{#if problem && !asking}
			<div class="panel row" role="alert">
				<p class="error">{problem}</p>
				{#if !skins}<button type="button" onclick={() => act(load)}>Try again</button>{/if}
			</div>
		{/if}
		{#if skins}
			<div class="desk">
				<section class="stage stack" aria-label={shown?.name ?? 'Preview'}>
					{#if shown}
						{const skin = $derived(shown)}
						<div class="floor">
							<SkinView
								bind:this={player}
								pixels={skin.pixels}
								slim={skin.slim}
								cape={edition === 'java' ? cape?.pixels : undefined}
								label="{skin.name} on a player"
							/>
							<div class="row turns">
								<button type="button" onclick={() => player?.facing()}>Front</button>
								<button type="button" onclick={() => player?.behind()}>Back</button>
								<button type="button" onclick={animate}><Icon name="play" />Animations</button>
							</div>
						</div>
						<div class="about">
							<svelte:element this={`h${level + 1}`} class="name">{skin.name}</svelte:element>
							<p class="muted">{skin.slim ? 'Slim' : 'Wide'} arms{skin.by ? `, made by ${skin.by}` : ''}</p>
							{#if isWorn(skin)}<p>
									<Badge tone="ok">{account ? `${account.name} wears this` : 'You wear this'}</Badge>
								</p>{/if}
						</div>
						{#if !locked}
							{#if edition === 'bedrock'}
								<button type="button" class="primary big" disabled={busy} onclick={() => save(skin)}>
									<Icon name="download" />Save for Bedrock
								</button>
								<p class="muted how">
									Then in Minecraft: Dressing Room, Classic Skins, Owned, Import, Choose new skin, and pick
									the file.
								</p>
							{:else if !isWorn(skin)}
								<button type="button" class="primary big" disabled={busy} onclick={() => wear(skin)}>
									Wear it
								</button>
							{/if}
							<div class="row more">
								<button type="button" onclick={() => (editing = { ...skin, from: skin.id, edition })}>
									<Icon name="edit" />Edit
								</button>
								{#if store.link && !isClassic(skin) && skin !== account && edition === 'java'}
									<a class="button" href={store.link(skin)} download="{skin.name}.png">
										<Icon name="download" />Download
									</a>
								{/if}
								{#if !isClassic(skin) && skin !== account}
									{const other = $derived(edition === 'java' ? 'bedrock' : 'java')}
									{#if shared(skin)}
										<Copy text={shared(skin)!} what="Link to {skin.name}" label="Share" />
									{/if}
									<button type="button" disabled={busy} onclick={() => copy(skin, other)}>
										<Icon name="copy" />Copy to {other === 'java' ? 'Java' : 'Bedrock'}
									</button>
									<button
										type="button"
										class="quiet"
										aria-label="Delete {skin.name}"
										title="Delete"
										onclick={() => ask(skin.name, () => remove(skin.id))}
									>
										<Icon name="trash" />
									</button>
								{/if}
							</div>
						{/if}
					{/if}
				</section>

				<div class="stack library">
					<div class="picks" role="radiogroup" aria-label="What to choose from">
						{#each [['mine', 'My skins'], ['free', 'Free skins'], ['public', 'Public skins'], ['capes', 'Capes']] as const as [value, name] (value)}
							{#if value !== 'capes' || (!locked && edition === 'java')}
								<label><input type="radio" name="skin-tab" {value} bind:group={tab} />{name}</label>
							{/if}
						{/each}
					</div>
					{#if tab === 'mine'}
						<ul class="grid">
							{#if !locked}
								<li class="add">
									<button
										type="button"
										onclick={() =>
											(editing = { from: '', name: 'My skin', slim: false, edition, pixels: fox() })}
									>
										<Icon name="edit" />Draw a skin
									</button>
									<button type="button" disabled={busy} onclick={() => input.click()}>
										<Icon name="upload" />Upload a PNG
									</button>
									<button type="button" disabled={busy} onclick={() => ((problem = ''), (asking = true))}>
										<Icon name="person" />From a player
									</button>
								</li>
							{/if}
							{@render skinCards(mine, shown?.id ?? '')}
						</ul>
						{#if !mine.length}
							<p class="muted">
								No skin for {edition === 'java' ? 'Java' : 'Bedrock'} Edition yet. Draw one, upload one, or choose
								a free one.
							</p>
						{/if}
					{:else if tab === 'free'}
						<input type="search" aria-label="Search free skins" placeholder="Search" bind:value={wanted} />
						<p class="muted">
							Steve and Alex, and skins that their makers gave away for anybody to use (CC0, from the Luanti
							skin database).
						</p>
						<ul class="grid">{@render skinCards(found, shown?.id ?? '')}</ul>
						{#if !found.length}<p class="muted" role="status">No free skin has that name.</p>{/if}
						{#if !locked && /^\w{1,16}$/.test(wanted.trim())}
							<button
								type="button"
								onclick={() => ((playerName = wanted.trim()), (problem = ''), (asking = true))}
							>
								<Icon name="person" />Get the skin of the player “{wanted.trim()}”
							</button>
						{/if}
					{:else if tab === 'public'}
						<PublicSkins bind:items={listed}>
							{#snippet cards(items)}
								<ul class="grid">
									{@render skinCards(
										offered.filter((s) => items.some((i) => i.id === s.id)),
										shown?.id ?? ''
									)}
								</ul>
							{/snippet}
						</PublicSkins>
					{:else}
						<p class="muted">{seen}</p>
						<Capes
							{capes}
							label="Cape"
							disabled={busy}
							onwear={wearCape}
							onremove={(c) => ask(c.name, () => removeCape(c.id))}
						/>
					{/if}
				</div>
			</div>
			<div class="small">
				<Dialog bind:open={deleting} title="Delete {doomed.name}?">
					<div class="stack">
						<p>It is deleted for good, here and in the launcher.</p>
						<div class="answers">
							<button type="button" onclick={() => (deleting = false)}>Cancel</button>
							<button
								type="button"
								class="destroy"
								onclick={() => {
									deleting = false;
									doomed.remove();
								}}
							>
								Delete
							</button>
						</div>
					</div>
				</Dialog>
				<Dialog bind:open={trying} title="Animations">
					{#if trying && shown}
						<div class="try stack">
							<SkinView
								pixels={shown.pixels}
								slim={shown.slim}
								cape={edition === 'java' ? cape?.pixels : undefined}
								{motion}
								label="{shown.name} moving"
							/>
							<div class="picks" role="radiogroup" aria-label="Animation">
								{#each MOTIONS as [value, name] (value)}
									<label><input type="radio" name="skin-motion" {value} bind:group={motion} />{name}</label>
								{/each}
							</div>
						</div>
					{/if}
				</Dialog>
				<Dialog bind:open={asking} title="Skin of a player">
					<form class="stack" onsubmit={fetchPlayer}>
						<label class="stack">
							Name in Minecraft: Java Edition
							<input
								bind:value={playerName}
								required
								maxlength="16"
								pattern="[A-Za-z0-9_]+"
								autocomplete="off"
								spellcheck="false"
							/>
						</label>
						<p class="muted">The skin comes from Mojang. It stays the work of whoever made it.</p>
						{#if problem}<p class="error" role="alert">{problem}</p>{/if}
						<div class="answers">
							<button type="button" onclick={() => (asking = false)}>Cancel</button>
							<button class="primary" disabled={busy}>Add it</button>
						</div>
					</form>
				</Dialog>
			</div>
		{:else if busy}<Loading />{/if}
	</div>
{/if}

<style>
	.small {
		display: contents;
		--dialog: 28rem;
	}
	header {
		justify-content: space-between;
	}
	.desk {
		display: grid;
		align-items: start;
		gap: 1.25rem;
	}
	.stage {
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		text-align: center;
	}
	/* On a phone the button to wear it must not sit a screen away. */
	@media (max-width: 40rem) {
		.stage .floor {
			--tall: clamp(13rem, 32vh, 20rem);
		}
	}
	.try {
		--tall: min(22rem, 45dvh);
		width: min(28rem, 100%);
		margin-inline: auto;
	}
	.try .picks {
		flex-wrap: wrap;
		justify-content: center;
	}
	/* Something to stand on. */
	.floor {
		--tall: clamp(16rem, 42vh, 26rem);
		position: relative;
		border-radius: 0.9rem;
		background:
			radial-gradient(60% 8% at 50% 80%, rgb(0 0 0 / 0.28), transparent 70%),
			linear-gradient(var(--ground), var(--hover));
	}
	.turns {
		justify-content: center;
		padding: 0.5rem;
	}
	.turns button {
		min-height: 2rem;
		font-size: var(--small);
	}
	.about p {
		margin: 0.25rem 0 0;
	}
	.big {
		justify-content: center;
		width: 100%;
		min-height: 3rem;
		font-size: 1.125rem;
	}
	.how {
		font-size: var(--small);
	}
	.more {
		justify-content: center;
	}
	@container (min-width: 44rem) {
		.desk {
			grid-template-columns: 22rem minmax(0, 1fr);
		}
		/* The player stays in sight while the choice goes on. */
		.stage {
			position: sticky;
			top: var(--skin-top, 0.5rem);
		}
	}
	.name {
		font-size: 1.375rem;
		overflow-wrap: anywhere;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	.card {
		display: grid;
		align-content: start;
		justify-items: center;
		gap: 0.25rem;
		width: 100%;
		height: 100%;
		padding: 0.5rem 0.5rem 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		font-weight: 400;
		white-space: normal;
		overflow-wrap: anywhere;
	}
	.card:hover {
		background: var(--hover);
	}
	.card[aria-pressed='true'] {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	.card span {
		max-width: 100%;
	}
	/* The ways to get another one stand over all of them. */
	.add {
		grid-column: 1 / -1;
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		padding: 0.75rem;
		border: 2px dashed var(--line);
		border-radius: var(--radius-lg);
	}
	small.on {
		color: var(--ok);
		font-weight: 500;
	}
</style>
