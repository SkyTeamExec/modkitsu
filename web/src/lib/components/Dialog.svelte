<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from './Icon.svelte';
	let { open = $bindable(), title, children }: { open: boolean; title: string; children: Snippet } = $props();
	const id = $props.id();
	let dialog: HTMLDialogElement;
	$effect(() => {
		if (open) dialog.showModal();
		else dialog.close();
	});
</script>

<!-- The browser keeps focus inside, closes on Escape and returns focus afterwards. -->
<dialog bind:this={dialog} aria-labelledby={id} closedby="any" onclose={() => (open = false)}>
	<header>
		<h2 {id}>{title}</h2>
		<button type="button" class="quiet" aria-label="Close" onclick={() => (open = false)}>
			<Icon name="close" />
		</button>
	</header>
	{@render children()}
</dialog>

<style>
	dialog {
		width: min(64rem, 100vw - 2rem);
		max-height: calc(100dvh - 2rem);
		margin: auto;
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--surface);
		color: inherit;
		transition:
			opacity 0.15s,
			transform 0.15s;
	}
	dialog[open] {
		@starting-style {
			opacity: 0;
			transform: scale(0.98);
		}
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.6);
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 0.75rem;
	}
</style>
