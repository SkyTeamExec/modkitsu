<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Loading from '#lib/components/Loading.svelte';
	import { read } from '#lib/skin/picture.ts';
	import { MOTIONS, type Motion } from '#lib/skin/poses.ts';
	import { isSlim, type Pixels } from '#lib/skin/skin.ts';
	import SkinView from '#lib/skin/SkinView.svelte';
	import { action } from '#lib/upload.ts';
	import { page } from '$app/state';

	let { data } = $props();
	let motion = $state<Motion>('stand');
	let pixels = $state<Pixels>();
	let png: Blob;
	let gone = $state(false);
	let busy = $state(false);
	let added = $state(false);
	let problem = $state('');

	// Only another skin starts over; an action loads the same data again.
	let shown = $derived(data.picture);

	$effect(() => {
		const picture = shown;
		pixels = undefined;
		gone = added = false;
		void (async () => {
			const answer = await fetch(picture);
			if (!answer.ok) throw new Error();
			png = await answer.blob();
			pixels = await read(png);
		})().catch(() => (gone = true));
	});

	async function add() {
		busy = true;
		problem = '';
		try {
			await action('add', { name: data.name, slim: String(isSlim(pixels!)), edition: 'java', png });
			added = true;
		} catch (e) {
			problem = (e as Error).message || 'It was not added. Try again soon.';
		}
		busy = false;
	}
</script>

<Head title="{data.name}, a skin" />
<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<div class="shared stack">
	<h1>{data.name}</h1>
	{#if gone}
		<p class="error" role="alert">This skin is not here any more.</p>
	{:else if !pixels}
		<Loading />
	{:else}
		<SkinView {pixels} slim={isSlim(pixels)} {motion} label="{data.name} on a player" />
		<div class="picks" role="radiogroup" aria-label="Animation">
			{#each MOTIONS as [value, name] (value)}
				<label><input type="radio" name="skin-motion" {value} bind:group={motion} />{name}</label>
			{/each}
		</div>
		<div class="row answers">
			{#if added}
				<p role="status">Added. <a href="/settings/skins">See your skins</a></p>
			{:else if page.data.user}
				<button type="button" class="primary" disabled={busy} onclick={add}>Add to my skins</button>
			{:else}
				<a
					class="button primary"
					href="/signin?next={encodeURIComponent(page.url.pathname + page.url.search)}"
				>
					Sign in to add it
				</a>
			{/if}
			<a class="button" href={data.picture} download="{data.name}.png"><Icon name="download" />Download</a>
		</div>
		{#if problem}<p class="error" role="alert">{problem}</p>{/if}
	{/if}
</div>

<style>
	.shared {
		--tall: min(24rem, 50dvh);
		width: min(28rem, 100%);
		margin-inline: auto;
		text-align: center;
	}
	.picks,
	.answers {
		flex-wrap: wrap;
		justify-content: center;
	}
</style>
