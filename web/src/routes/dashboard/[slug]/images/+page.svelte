<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Picture from '#lib/components/Picture.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Upload from '#lib/components/Upload.svelte';
	import { submit } from '#lib/form.ts';
	import { poll } from '#lib/poll.ts';

	let { data, form } = $props();
	const accept = 'image/png,image/jpeg,image/webp';
	const hint = 'PNG, JPEG or WebP, up to 5 MiB';
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	// Catalog hears of an upload a moment after it is complete.
	let sent = $state<string[]>([]);
	let waiting = $derived(
		sent.filter((sha) => sha !== data.project.icon && !data.project.gallery.includes(sha))
	);
	$effect(() => {
		if (waiting.length) return poll(1500);
	});
	function onuploaded(sha512: string) {
		sent = [...waiting, sha512];
	}
	function removing(sha512: string) {
		sent = sent.filter((sha) => sha !== sha512);
	}
</script>

<Head title="Images of {data.project.title}" />

{#snippet remove(sha512: string, label: string)}
	<form
		method="POST"
		action="?/remove"
		onsubmit={() => removing(sha512)}
		{@attach enhance(submit('Image removed'))}
	>
		<button
			class="danger"
			name="sha512"
			value={sha512}
			data-confirm="Remove this image from the project?"
			data-action="Remove"
		>
			Remove<span class="visually-hidden"> {label}</span>
		</button>
	</form>
{/snippet}

<p role="status">{waiting.length ? 'Adding the image to the project' : ''}</p>
<Problem {problem} />

<div class="split">
	<section class="stack panel">
		<h2>Gallery</h2>
		{#if data.images.length}
			<ul>
				{#each data.images as image, n (image.sha512)}
					<li>
						<Picture src={image.cover} alt="Gallery image {n + 1}" width={640} height={360} />
						{@render remove(image.sha512, `gallery image ${n + 1}`)}
					</li>
				{/each}
			</ul>
		{:else}
			<p class="muted">No images yet. Screenshots help people decide.</p>
		{/if}
		<Upload label="Add to the gallery" {hint} {accept} fields={{ purpose: 'gallery' }} {onuploaded} />
	</section>

	<section class="stack panel">
		<h2>Icon</h2>
		<div class="row icon">
			<ProjectIcon icon={data.icon} type={data.project.type} />
			{#if data.project.icon}{@render remove(data.project.icon, 'icon')}{:else}<p class="muted">
					No icon yet
				</p>{/if}
		</div>
		<Upload
			label="New icon"
			hint="{hint}. It is cut to a square."
			{accept}
			fields={{ purpose: 'icon' }}
			{onuploaded}
		/>
	</section>
</div>

<style>
	[role='status']:empty {
		position: absolute;
	}
	.icon {
		--size: 6rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(14rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li :global(img) {
		border-radius: var(--radius-lg);
	}
	li {
		display: grid;
		justify-items: start;
		gap: 0.5rem;
	}
</style>
