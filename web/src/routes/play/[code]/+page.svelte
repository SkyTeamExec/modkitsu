<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { ComponentProps } from 'svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import PlayView from '#lib/components/PlayView.svelte';
	import { change, inLauncher } from '#lib/fleet.ts';

	let { data } = $props();
	let p = $derived(data.server);
	let mods = $state.raw<ComponentProps<typeof PlayView>['mods']>();
	// News of the players loads the page again; the mods stay in sight until the new ones are there.
	$effect(() => {
		const asked = data.mods;
		void asked.then((list) => asked === data.mods && (mods = list));
	});
	const hide = () => change(data.csrf, 'PATCH', `/v1/admin/fleet/servers/${p.id}`, { hidden: !p.hidden });
</script>

<Head title={p.title} about={p.description.slice(0, 200) || `Play on ${p.title} with ModKitsu.`} />

<PlayView page={p} owner={data.owner} {mods}>
	{#snippet back()}<a class="button" data-back href="/server-list"><Icon name="left" />Back</a>{/snippet}
	{#snippet actions()}
		{#if p.may_join}
			<button
				class="primary needs-js"
				disabled={!p.running}
				onclick={() => inLauncher(p.code, () => goto('/launcher'))}
			>
				<Icon name="play" filled />Play
			</button>
		{:else if !data.signedIn}
			<a class="button primary" href="/login?next={encodeURIComponent(page.url.pathname)}">Sign in to join</a>
		{/if}
		{#if p.address}<Copy text={p.address} what="Address" label="Copy address" />{/if}
		<Copy text="{page.url.origin}/play/{p.code}" what="Link" label="Copy link" />
		{#if data.admin && p.public}
			<button onclick={hide}>
				<Icon name="ban" />{p.hidden ? 'Put back on the list' : 'Take off the list'}
			</button>
		{/if}
	{/snippet}
</PlayView>
