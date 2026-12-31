<script lang="ts">
	import { toast } from '#lib/toast.svelte.ts';
	import Icon from './Icon.svelte';
	// Files that are dropped anywhere on the page. A shortcut: a button on the page has to do the same.
	type Props = {
		/** What happens with them, such as "Drop to add a skin". */
		title: string;
		/** What can be dropped, in words. */
		about: string;
		/** The ends of their names, such as ".png". */
		ends: string[];
		take: (files: File[]) => void;
		/** Why nothing can be dropped now. */
		closed?: string;
	};
	let { title, about, ends, take, closed }: Props = $props();
	let over = $state(false);

	/** Whether this is for the page: files, and no field or list below the pointer that takes them itself. */
	const mine = (e: DragEvent) =>
		!e.defaultPrevented &&
		!!e.dataTransfer?.types.includes('Files') &&
		!(e.target instanceof HTMLInputElement) &&
		!document.querySelector('dialog[open]');
	function hover(e: DragEvent) {
		over = mine(e);
		if (!over) return;
		e.preventDefault();
		e.dataTransfer!.dropEffect = closed ? 'none' : 'copy';
	}
	function drop(e: DragEvent) {
		over = false;
		if (!mine(e)) return;
		e.preventDefault();
		if (closed) return;
		const files = [...e.dataTransfer!.files];
		const fit = files.filter((f) => ends.some((end) => f.name.toLowerCase().endsWith(end)));
		if (fit.length) take(fit);
		if (fit.length < files.length)
			toast(`${files.find((f) => !fit.includes(f))!.name} does not belong here. ${about}`);
	}
</script>

<svelte:document
	ondragenter={hover}
	ondragover={hover}
	ondragleave={(e) => {
		// Only when the pointer leaves the window; from one element to the next it comes with the other one.
		if (!e.relatedTarget) over = false;
	}}
	ondrop={drop}
/>

{#if over}
	<div class={{ closed }} aria-hidden="true">
		<p>
			<Icon name={closed ? 'ban' : 'upload'} />
			<strong>{closed ?? title}</strong>
			{#if !closed}<span>{about}</span>{/if}
		</p>
	</div>
{/if}

<style>
	div {
		position: fixed;
		inset: 0;
		z-index: 50;
		display: grid;
		place-items: center;
		padding: 1rem;
		background: color-mix(in oklab, var(--surface) 72%, transparent);
		/* What lies below stays the target, so a list of its own still takes them. */
		pointer-events: none;
	}
	p {
		display: grid;
		justify-items: center;
		gap: 0.35rem;
		max-width: 30rem;
		padding: 2.25rem 2.75rem;
		border: 2px dashed var(--accent);
		border-radius: var(--radius-lg);
		background: var(--panel);
		box-shadow: var(--shadow);
		text-align: center;
	}
	.closed p {
		border-color: var(--line-strong);
	}
	p > :global(svg) {
		color: var(--accent);
		font-size: 2.25rem;
	}
	.closed p > :global(svg) {
		color: var(--ink-2);
	}
	strong {
		font-size: 1.2rem;
	}
	span {
		color: var(--ink-2);
	}
</style>
