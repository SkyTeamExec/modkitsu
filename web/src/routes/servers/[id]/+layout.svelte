<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
	import Status from '#lib/components/Status.svelte';
	import { change, watch } from '#lib/fleet.ts';

	let { data, children } = $props();
	let s = $derived(data.server);
	let may = $derived(new Set(s.permissions ?? []));
	let settling = $derived(['installing', 'starting', 'stopping'].includes(s.status));
	let up = $derived(['starting', 'running', 'stopping'].includes(s.status));
	const power = (action: string) => change(data.csrf, 'POST', `/v1/servers/${s.id}/power`, { action });
	let parts = $derived([
		{ href: `/servers/${s.id}`, label: 'Console', icon: 'code' as const },
		...(may.has('console.read')
			? [{ href: `/servers/${s.id}/usage`, label: 'Usage', icon: 'charts' as const }]
			: []),
		...(may.has('file.read')
			? [{ href: `/servers/${s.id}/files`, label: 'Files', icon: 'folder' as const }]
			: []),
		...(may.has('members')
			? [{ href: `/servers/${s.id}/members`, label: 'Members', icon: 'people' as const }]
			: []),
		{ href: `/servers/${s.id}/settings`, label: 'Settings', icon: 'settings' as const }
	]);
</script>

<Head title={s.name} />

<div class="stack">
	{#key settling}<span hidden {@attach watch(settling ? 3 : 10)}></span>{/key}
	<a href="/servers" class="back"><Icon name="back" />Your servers</a>
	<div class="row head">
		<div>
			<h1>{s.name}</h1>
			<p class="muted">
				<Status status={s.status} />
				{s.loader}
				{s.game_version}, port {s.port}{#if s.status === 'running'}, {s.memory_used_mb} of {s.memory_mb} MB{/if}
			</p>
		</div>
		{#if may.has('power')}
			<div class="row">
				<button class="primary" disabled={up || s.status === 'installing'} onclick={() => power('start')}>
					<Icon name="play" />Start
				</button>
				<button disabled={!up} onclick={() => power('restart')}><Icon name="history" />Restart</button>
				<button disabled={!up} onclick={() => power('stop')}><Icon name="stop" />Stop</button>
				{#if s.status === 'stopping'}<button class="danger" onclick={() => power('kill')}>
						Force stop
					</button>{/if}
			</div>
		{/if}
	</div>
	{#if s.error}<p class="problem" role="alert">{s.error}</p>{/if}
	<SideNav label="Server" {parts} />
	{@render children()}
</div>

<style>
	.back {
		justify-self: start;
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
	}
	.problem {
		color: var(--bad);
		overflow-wrap: anywhere;
	}
</style>
