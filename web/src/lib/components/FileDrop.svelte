<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { formatBytes } from '#lib/content.ts';
	import Icon from './Icon.svelte';
	// A box to drop files on, or to press and choose them. The file field lies over all of it, so dropping,
	// the keyboard and forms work as the browser does them; only its own looks are gone.
	// `what` names the file in the box, for where no label stands above it.
	type Props = HTMLInputAttributes & { files?: FileList; preview?: string; what?: string };
	let { files = $bindable(), preview = '', what = '', onchange, ...rest }: Props = $props();
	let over = $state(false);
	let chosen = $derived(files?.[0]);
	let field: HTMLInputElement;
	// Whoever forgets the file empties the field too, so the same one can be chosen again.
	$effect(() => {
		if (!files) field.value = '';
	});

	function changed(e: Event & { currentTarget: HTMLInputElement }) {
		const { currentTarget } = e;
		onchange?.(e);
		// After it: who takes the files right away empties the field, and no name stays behind.
		files = currentTarget.files ?? undefined;
	}
</script>

<div class={['drop', { over }]}>
	<input
		type="file"
		bind:this={field}
		aria-label={what ? `Drop ${what} here or press to choose` : undefined}
		{...rest}
		onchange={changed}
		ondragenter={() => (over = true)}
		ondragleave={() => (over = false)}
		ondrop={() => (over = false)}
		{@attach (field) => {
			const empty = () => (files = undefined);
			field.form?.addEventListener('reset', empty);
			return () => field.form?.removeEventListener('reset', empty);
		}}
	/>
	{#if preview}<img src={preview} alt="" />{:else}<Icon name="upload" />{/if}
	<span>
		{#if chosen}<strong>{chosen.name}</strong> {formatBytes(chosen.size)}
		{:else}<strong>Drop {what || 'a file'} here</strong> or press to choose{/if}
	</span>
</div>

<style>
	.drop {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.9rem;
		min-height: 5rem;
		padding: 0.75rem 1.1rem;
		border: 2px dashed var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--panel);
		color: var(--ink-2);
		overflow-wrap: anywhere;
	}
	.drop:hover,
	.over {
		border-color: var(--accent);
		background: var(--hover);
	}
	.drop:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	input {
		position: absolute;
		inset: 0;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	strong {
		color: var(--ink);
	}
	.drop > :global(svg) {
		flex: none;
		width: 1.75rem;
		height: 1.75rem;
	}
	img {
		width: 3.5rem;
		height: 3.5rem;
		border-radius: var(--radius);
		object-fit: cover;
	}
</style>
