<script lang="ts" module>
	export type Kept = { id: string; name: string; slim: boolean; active: boolean; url: string };
	/** Where skins are kept: the site asks its API, the launcher its core. */
	export type Store = {
		list: () => Promise<Kept[]>;
		picture: (skin: Kept) => Promise<Blob>;
		add: (name: string, slim: boolean, png: Blob) => Promise<unknown>;
		wear: (skin: Kept, png: Blob) => Promise<unknown>;
		remove: (id: string) => Promise<unknown>;
		/** Skins everybody has, to wear or to begin from. */
		classics?: () => Promise<{ name: string; slim: boolean; png: Blob }[]>;
		/** An address to download a skin from, where there is one. */
		link?: (skin: Kept) => string;
	};
	type Draft = { from: string; name: string; slim: boolean; pixels: Pixels };
	/** Whoever goes to another page while drawing finds it again. */
	let left: Draft | undefined;
</script>

<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { toast } from '#lib/toast.svelte.ts';
	import { png, read } from './picture.ts';
	import { fox, isSlim, type Pixels } from './skin.ts';
	import SkinEditor from './SkinEditor.svelte';
	import SkinFront from './SkinFront.svelte';
	import SkinView from './SkinView.svelte';
	// `level` 2 is for a page that has its heading already.
	// `locked` stands where the buttons would be, for whoever may only look.
	type Props = { store: Store; worn: string; level?: 1 | 2; locked?: Snippet };
	let { store, worn, level = 1, locked }: Props = $props();

	type Shown = Kept & { pixels: Pixels };
	let skins = $state.raw<Shown[]>();
	let classics: Promise<Shown[]> | undefined;
	const isClassic = (s: Kept) => s.id.startsWith('classic ');
	let chosen = $state('');
	let shown = $derived(skins?.find((s) => s.id === chosen) ?? skins?.find((s) => s.active) ?? skins?.[0]);
	let problem = $state('');
	let busy = $state(false);
	let deleting = $state(false);
	let editing = $state.raw(left);
	let draft: Draft | undefined;
	$effect(() => () => (left = editing && draft));
	let input = $state<HTMLInputElement>()!;

	async function load() {
		// They never change under one id, so each is only fetched once.
		const known = new Map(skins?.map((s) => [s.id, s.pixels]));
		// Without these the others are still worth showing.
		classics ??= Promise.resolve(store.classics?.() ?? [])
			.then((all) =>
				Promise.all(
					all.map(async ({ name, slim, png }) => {
						const pixels = await read(png);
						return { id: `classic ${name}`, name, slim, active: false, url: '', pixels };
					})
				)
			)
			.catch(() => ((classics = undefined), []));
		const [all, given] = await Promise.all([store.list(), classics]);
		const mine = await Promise.all(
			all.map(async (s) => ({ ...s, pixels: known.get(s.id) ?? (await read(await store.picture(s))) }))
		);
		skins = [...mine, ...given];
	}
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
	$effect(() => untrack(() => void act(load)));

	/** Adds one and looks at it. */
	async function add(name: string, slim: boolean, pixels: Pixels) {
		const old = new Set(skins?.map((s) => s.id));
		await store.add(name, slim, await png(pixels));
		await load();
		const added = skins!.find((s) => !old.has(s.id));
		if (added) chosen = added.id;
		return added;
	}
	const wear = (skin: NonNullable<typeof shown>) =>
		act(async () => {
			const same = (s: Shown) =>
				!isClassic(s) && s.slim === skin.slim && s.pixels.every((v, n) => v === skin.pixels[n]);
			// One that everybody has becomes one's own first, but only once.
			const own = isClassic(skin)
				? (skins!.find(same) ?? (await add(skin.name, skin.slim, skin.pixels)))
				: skin;
			if (!own) throw new Error('That did not work. Try again.');
			await store.wear(own, await png(own.pixels));
			chosen = own.id;
			await load();
			toast(worn);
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
	async function save(made: { name: string; slim: boolean; pixels: Pixels }, copy: boolean) {
		const old = copy ? undefined : skins?.find((s) => s.id === editing?.from);
		const done = await act(async () => {
			const added = await add(made.name, made.slim, made.pixels);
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

{#if editing}
	<SkinEditor
		start={editing}
		existing={!!editing.from}
		{level}
		{busy}
		{problem}
		onsave={save}
		ondraft={(made) => (draft = { ...made, from: editing!.from })}
		onclose={() => ((editing = undefined), (problem = ''))}
	/>
{:else}
	<div class="stack">
		{#snippet ways()}
			<div class="row">
				<button
					type="button"
					class="primary"
					onclick={() => (editing = { from: '', name: 'My skin', slim: false, pixels: fox() })}
				>
					<Icon name="edit" />Draw a skin
				</button>
				<button type="button" disabled={busy} onclick={() => input.click()}>
					<Icon name="upload" />Upload a PNG
				</button>
			</div>
		{/snippet}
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
			{#if locked}{@render locked()}{:else if skins?.length}{@render ways()}{/if}
		</header>
		{#if problem}
			<div class="panel row" role="alert">
				<p class="error">{problem}</p>
				{#if !skins}<button type="button" onclick={() => act(load)}>Try again</button>{/if}
			</div>
		{/if}
		{#if shown && skins}
			{const skin = $derived(shown)}
			<div class="desk">
				<section class="panel stack" aria-label={skin.name}>
					<SkinView pixels={skin.pixels} slim={skin.slim} label="{skin.name} on a player" />
					<div>
						<svelte:element this={`h${level + 1}`} class="name">{skin.name}</svelte:element>
						<p class="muted">{skin.slim ? 'Slim' : 'Wide'} arms</p>
					</div>
					{#if !locked}<div class="row">
							{#if skin.active}<Badge tone="ok">You wear this</Badge>
							{:else}
								<button type="button" class="primary" disabled={busy} onclick={() => wear(skin)}>
									Wear it
								</button>
							{/if}
							<button
								type="button"
								onclick={() => (editing = { ...skin, from: isClassic(skin) ? '' : skin.id })}
							>
								<Icon name="edit" />Edit
							</button>
							{#if store.link && !isClassic(skin)}
								<a
									class="button"
									href={store.link(skin)}
									download="{skin.name}.png"
									aria-label="Download the PNG"
									title="Download the PNG"
								>
									<Icon name="download" />
								</a>
							{/if}
							{#if !isClassic(skin)}<button
									type="button"
									class="quiet"
									aria-label="Delete {skin.name}"
									title="Delete"
									onclick={() => (deleting = true)}
								>
									<Icon name="trash" />
								</button>{/if}
						</div>{/if}
				</section>
				<ul>
					{#each skins as s (s.id)}
						<li>
							<button type="button" aria-pressed={s.id === skin.id} onclick={() => (chosen = s.id)}>
								<SkinFront pixels={s.pixels} slim={s.slim} />
								<span>{s.name}</span>
								{#if s.active}<small>Worn</small>{:else if isClassic(s)}<small class="muted">
										Default
									</small>{/if}
							</button>
						</li>
					{/each}
				</ul>
			</div>
			<div class="small">
				<Dialog bind:open={deleting} title="Delete {skin.name}?">
					<div class="stack">
						<p>It is deleted for good, here and in the launcher.</p>
						<div class="answers">
							<button type="button" onclick={() => (deleting = false)}>Cancel</button>
							<button
								type="button"
								class="destroy"
								onclick={() => {
									deleting = false;
									remove(skin.id);
								}}
							>
								Delete
							</button>
						</div>
					</div>
				</Dialog>
			</div>
		{:else if skins}
			<EmptyState title="No skins yet">
				<p>Draw one on a player in 3D, or upload one you have.</p>
				{#if !locked}{@render ways()}{/if}
			</EmptyState>
		{:else if busy}<p class="panel" role="status">Loading…</p>{/if}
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
		gap: 1rem;
	}
	@container (min-width: 44rem) {
		.desk {
			grid-template-columns: 21rem minmax(0, 1fr);
		}
	}
	.name {
		font-size: 1.375rem;
		overflow-wrap: anywhere;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li button {
		display: grid;
		align-content: start;
		justify-items: center;
		gap: 0.4rem;
		width: 100%;
		height: 100%;
		padding: 1rem 0.5rem 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		font-weight: 400;
		white-space: normal;
		overflow-wrap: anywhere;
	}
	li button:hover {
		background: var(--hover);
	}
	li button[aria-pressed='true'] {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	li span {
		max-width: 100%;
	}
	small:not(.muted) {
		color: var(--ok);
		font-weight: 500;
	}
</style>
