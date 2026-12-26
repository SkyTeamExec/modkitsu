<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Picture from '#lib/components/Picture.svelte';

	let { data } = $props();
	let open = $state(false);
	let shown = $state(0);
	let name = $derived((n: number) => `Image ${n + 1} of ${data.images.length} for ${data.project.title}`);
</script>

<Head title="Gallery of {data.project.title}" image={data.card} />

<section>
	<h2 class="visually-hidden">Gallery</h2>
	{#if data.images.length}
		<ul>
			{#each data.images as image, n (image.sha512)}
				<li>
					<!-- Without JavaScript the link opens the image itself. -->
					<a
						href={image.full.webp}
						onclick={(e) => {
							if (e.ctrlKey || e.metaKey || e.shiftKey) return;
							e.preventDefault();
							shown = n;
							open = true;
						}}
					>
						<Picture src={image.cover} alt={name(n)} width={640} height={360} />
					</a>
				</li>
			{/each}
		</ul>
		<Dialog bind:open title={name(shown)}>
			{#if open && data.images[shown]}
				<Picture src={data.images[shown].full} alt="" width={1600} height={900} />
			{/if}
		</Dialog>
	{:else}
		<EmptyState title="No images yet"><p>The team has not added screenshots.</p></EmptyState>
	{/if}
</section>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(16rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	a {
		display: block;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
	}
	a :global(img) {
		width: 100%;
		transition: scale 0.4s var(--spring);
	}
	a:hover :global(img) {
		scale: 1.03;
	}
</style>
