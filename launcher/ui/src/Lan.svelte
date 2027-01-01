<script lang="ts">
	import Copy from '#web/lib/components/Copy.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import { api } from './api.ts';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';
	let { id, open = $bindable() }: { id: string; open: boolean } = $props();
	let code = $state<string | null>(null);
	$effect(() => {
		if (open) act('world', async () => (code = await api.worldCode({ id })));
	});
	const start = () => act('world', async () => (code = await api.worldOpen({ id })));
	const stop = () =>
		act('world', async () => {
			await api.worldClose({ id });
			code = null;
		});
</script>

<div class="small">
	<Dialog bind:open title="Play with friends">
		<div class="stack">
			{#if code}
				<p>Your friends choose “Join a friend” in their launcher and type this code.</p>
				<div class="code">
					<strong>{code}</strong>
					<Copy text={code} what="Code" label="Copy" />
				</div>
				<p class="muted">
					They count against the players of your plan. The code ends when you close the game.
				</p>
			{:else}
				<ol>
					<li>In the game, open your world.</li>
					<li>Press Esc, choose “Open to LAN” and start it.</li>
					<li>Come back here and get a code.</li>
				</ol>
				<p class="muted">
					Nothing has to be set up in your router. Your friends need the same version of the game and the same
					mods, and a Microsoft account.
				</p>
			{/if}
			<div class="answers">
				{#if !app.me}
					<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
						{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
					</button>
				{:else if code}
					<button type="button" disabled={app.busy.world} onclick={stop}>Close to friends</button>
				{:else}
					<button type="button" onclick={() => (open = false)}>Cancel</button>
					<button type="button" class="primary" disabled={app.busy.world} onclick={start}>Get a code</button>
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
	ol {
		padding-left: 1.25rem;
	}
</style>
