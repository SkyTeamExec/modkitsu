<script lang="ts">
	import { untrack } from 'svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance } from './api.ts';
	import Confirm from './Confirm.svelte';
	import { act, app, keep } from './state.svelte.ts';
	import VersionFields from './VersionFields.svelte';
	import { what } from './words.ts';
	let { instance }: { instance: Instance } = $props();
	// A form begins with what is, and is the person's from then on.
	const first = untrack(() => $state.snapshot(instance));
	const id = first.id;

	let name = $state(first.name);
	let memory = $state<number | null>(first.memory);
	let javaArgs = $state(first.java_args);
	let java = $state(first.java ?? '');
	let width = $state<number | null>(first.size?.[0] ?? null);
	let height = $state<number | null>(first.size?.[1] ?? null);
	let usual = $derived(instance.loader === 'vanilla' ? 2048 : 4096);

	const save = (e: SubmitEvent) => {
		e.preventDefault();
		act('options', async () => {
			const size: [number, number] | null = width && height ? [width, height] : null;
			keep(
				await api.change({
					id,
					options: { name, memory, java_args: javaArgs, java: java.trim() || null, size }
				})
			);
			toast('Options saved');
		});
	};

	let game = $state(first.game);
	let loader = $state(first.loader);
	let build = $state(first.build);
	let ready = $state(false);
	let asking = $state(false);
	let other = $derived(game !== instance.game || loader !== instance.loader || build !== instance.build);
	let on = $derived(id in app.games);
	const move = () =>
		act(`install ${id}`, async () => {
			keep(await api.moveTo({ id, game, loader, build }));
			build = null;
			toast(`This is ${what({ game, loader })} now`);
		});
</script>

<form class="panel stack" onsubmit={save}>
	<Field label="Name">
		{#snippet control(own)}<input bind:value={name} maxlength="80" required {...own} />{/snippet}
	</Field>
	<Field
		label="Memory in MB"
		hint="Empty for {usual}. More than half of what your computer has makes everything slower."
	>
		{#snippet control(own)}
			<input type="number" bind:value={memory} min="512" max="65536" placeholder={String(usual)} {...own} />
		{/snippet}
	</Field>
	<div class="pair">
		<Field label="Width of the window">
			{#snippet control(own)}
				<input type="number" bind:value={width} min="320" max="16384" placeholder="854" {...own} />
			{/snippet}
		</Field>
		<Field label="Height of the window">
			{#snippet control(own)}
				<input type="number" bind:value={height} min="240" max="16384" placeholder="480" {...own} />
			{/snippet}
		</Field>
	</div>
	<details>
		<summary>Java</summary>
		<div class="stack">
			<Field label="Arguments for Java" hint="Only if somebody you trust told you what to write here.">
				{#snippet control(own)}<input bind:value={javaArgs} spellcheck="false" {...own} />{/snippet}
			</Field>
			<Field
				label="Your own Java"
				hint="The full path of java. Empty for the one Mojang made for this version."
			>
				{#snippet control(own)}<input bind:value={java} spellcheck="false" {...own} />{/snippet}
			</Field>
		</div>
	</details>
	<div><button class="primary" disabled={app.busy.options}>Save options</button></div>
</form>

<section class="panel stack">
	<h2>Version and loader</h2>
	<VersionFields bind:game bind:loader bind:build bind:ready />
	<div>
		<button
			type="button"
			disabled={!ready || !other || on || app.busy[`install ${id}`]}
			onclick={() => (asking = true)}
		>
			Change to {what({ game, loader })}
		</button>
	</div>
</section>

<Confirm bind:open={asking} title="Change to {what({ game, loader })}?" yes="Change" onyes={move}>
	{#if game !== instance.game}
		<p>Your worlds are copied first: Minecraft cannot take a world back to an older version.</p>
	{/if}
	{#if instance.items.some((i) => i.kind === 'mod')}
		<p>
			Mods that were made for {what(instance)} can stop the game from starting. Update them afterwards on the Content
			tab.
		</p>
	{/if}
	{#if game === instance.game}<p>Worlds and settings stay as they are.</p>{/if}
</Confirm>

<style>
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
		gap: 1rem;
	}
	summary {
		width: fit-content;
		font-weight: 500;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	details .stack {
		padding-top: 1rem;
	}
</style>
