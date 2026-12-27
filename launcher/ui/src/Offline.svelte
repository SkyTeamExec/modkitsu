<script lang="ts">
	import Badge from '#web/lib/components/Badge.svelte';
	import { api } from './api.ts';
	import { enter, enterCode } from './kit/pages.svelte.ts';
	import { act, app, lookAtLease, playsOffline } from './state.svelte.ts';
	import { aboutLease } from './words.ts';
	// The one name that ModKitsu bound to the account. It is only shown: nobody types another.
	let { play, label = 'Play offline' }: { play: () => unknown; label?: string } = $props();
	let about = $derived(aboutLease(app.lease));
	$effect(() => void lookAtLease());

	const sync = () =>
		act('lease', async () => {
			// Without a connection this says so, instead of opening a browser that cannot help.
			app.me ??= await api.me();
			if (!app.me) await enter();
			if (!app.me) return;
			if (app.owesCode) {
				app.asks = null;
				return enterCode();
			}
			app.lease = await api.syncOfflineIdentity();
		});
</script>

<div class="stack">
	{#if app.lease?.handle}
		<p class="name">
			<span class="visually-hidden">Your offline name:</span>
			<strong>{app.lease.handle}</strong>
			<Badge>{about.valid ? (about.soon ? 'Ends soon' : 'Offline') : 'Expired'}</Badge>
		</p>
	{/if}
	<p class={{ muted: about.valid && !about.soon }} role="status">{about.words}</p>
	<p class="muted">
		For singleplayer, a LAN and servers with <code>online-mode=false</code>. Other servers, Realms among them,
		need a Microsoft account. ModKitsu chooses the name, one for each account.
	</p>
	{#if !app.players?.all.length}
		<p>It also needs a Microsoft account that owns Minecraft: Java Edition on this computer.</p>
	{/if}
	<div class="answers">
		<button type="button" class={{ primary: playsOffline() }} disabled={!playsOffline()} onclick={play}>
			{label}
		</button>
		<button
			type="button"
			class={{ primary: !!app.players?.all.length && !about.valid }}
			disabled={app.busy.lease || app.busy.site}
			onclick={sync}
		>
			{#if app.busy.site}Go on in your browser{:else if app.busy.lease}Asking ModKitsu{:else}Re-sync with
				ModKitsu{/if}
		</button>
	</div>
</div>

<style>
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
	}
	strong {
		font-weight: 500;
		overflow-wrap: anywhere;
	}
</style>
