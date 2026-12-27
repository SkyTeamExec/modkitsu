<script lang="ts">
	import type { Snippet } from 'svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	// Asks before what cannot be undone.
	type Props = {
		open: boolean;
		title: string;
		yes: string;
		destroy?: boolean;
		onyes: () => void;
		children: Snippet;
	};
	let { open = $bindable(), title, yes, destroy = false, onyes, children }: Props = $props();
</script>

<div class="small">
	<Dialog bind:open {title}>
		<div class="stack">
			{@render children()}
			<div class="answers">
				<button type="button" onclick={() => (open = false)}>Cancel</button>
				<button
					type="button"
					class={destroy ? 'destroy' : 'primary'}
					onclick={() => {
						open = false;
						onyes();
					}}
				>
					{yes}
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 30rem;
	}
</style>
