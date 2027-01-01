<script lang="ts">
	import Copy from '#web/lib/components/Copy.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance } from './api.ts';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app, keep } from './state.svelte.ts';
	let { instance, open = $bindable() }: { instance: Instance; open: boolean } = $props();
	let id = $derived(instance.id);
	let share = $derived(instance.share?.mine ? instance.share : null);
	let own = $derived(instance.items.filter((i) => !i.source).length);
	const send = () =>
		act('share', async () => {
			const first = !share;
			keep(await api.share({ id }));
			toast(first ? 'Shared. Send the code to your friends.' : 'Your changes are shared');
		});
	const stop = () =>
		act('share', async () => {
			keep(await api.unshare({ id }));
			open = false;
			toast('No longer shared');
		});
</script>

<div class="small">
	<Dialog bind:open title="Share with a code">
		<div class="stack">
			<p class="muted">
				A code copies this instance: its projects in their versions and your game settings. No file is
				uploaded. You find it again on your other computers.
			</p>
			{#if own}
				<p>
					{own === 1 ? 'One file of your own is' : `${own} files of your own are`} only named: no site has
					{own === 1 ? 'it' : 'them'}.
				</p>
			{/if}
			{#if share}
				<div class="code">
					<strong>{share.code}</strong>
					<Copy text={share.code} what="Code" label="Copy" />
				</div>
			{/if}
			<div class="answers">
				{#if !app.me}
					<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
						{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
					</button>
				{:else if share}
					<button class="danger" type="button" disabled={app.busy.share} onclick={stop}>Stop sharing</button>
					<button type="button" class="primary" disabled={app.busy.share} onclick={send}>Send changes</button>
				{:else}
					<button type="button" onclick={() => (open = false)}>Cancel</button>
					<button type="button" class="primary" disabled={app.busy.share} onclick={send}>Get a code</button>
				{/if}
			</div>
		</div>
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 32rem;
	}
	.code {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 1rem;
	}
	.code strong {
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: 1.75rem;
		letter-spacing: 0.15em;
	}
</style>
