<script lang="ts">
	import type { Snippet } from 'svelte';
	import { browser } from '$app/env';
	import { play } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
	let { open = $bindable(), title, children }: { open: boolean; title: string; children: Snippet } = $props();
	const id = $props.id();
	// Only the server writes it. Svelte would write it again with every new title, and the browser would take
	// the dialog for closed while it still lies over the page.
	const first = browser ? {} : { open };
	let dialog: HTMLDialogElement;
	$effect(() => {
		if (open) {
			// Without scripts it is open from the start, but only a script can lay it over the page.
			dialog.removeAttribute('open');
			dialog.showModal();
			play(
				dialog,
				{ opacity: [0, 1], transform: ['translateY(24px) scale(0.95)', 'translateY(0px) scale(1)'] },
				'soft'
			);
		} else dialog.close();
	});
</script>

<!-- The browser keeps focus inside, closes on Escape and returns focus afterwards. It may say so late,
     when the dialog is already open again. -->
<dialog
	bind:this={dialog}
	{...first}
	aria-labelledby={id}
	closedby="any"
	onclose={() => dialog.open || (open = false)}
>
	<header>
		<h2 {id}>{title}</h2>
		<button type="button" class="quiet needs-js" aria-label="Close" onclick={() => (open = false)}>
			<Icon name="close" />
		</button>
	</header>
	{@render children()}
</dialog>

<style>
	dialog {
		width: min(var(--dialog, 64rem), 100vw - 2rem);
		max-height: calc(100dvh - 2rem);
		margin: auto;
		padding: 1rem;
		overscroll-behavior: contain;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		color: inherit;
	}
	/* Without scripts, and until they run, it lies in the page and not above all of it. */
	dialog[open]:not(:modal) {
		z-index: 2;
	}
	dialog::backdrop {
		background: rgb(var(--veil) / 0.7);
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 0.75rem;
	}
</style>
