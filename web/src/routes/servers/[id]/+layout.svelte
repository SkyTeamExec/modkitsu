<script lang="ts">
	import Flag from '#lib/components/Flag.svelte';
	import Head from '#lib/components/Head.svelte';
	import HostHead from '#lib/components/HostHead.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { now } from '#lib/beats.svelte.ts';
	import { TAKES } from '#lib/content.ts';
	import { change, software, watch, whereabouts } from '#lib/fleet.ts';

	let { data, children } = $props();
	let s = $derived(now(data.server));
	let may = $derived(new Set(s.permissions ?? []));
	let settling = $derived(['installing', 'starting', 'stopping'].includes(s.status));
	let up = $derived(['starting', 'running', 'stopping'].includes(s.status));
	const power = (action: string) => change(data.csrf, 'POST', `/v1/servers/${s.id}/power`, { action });
	let tabs = $derived.by(() => {
		const at = `/servers/${s.id}`;
		const list: [string, string][] = [[at, 'Overview']];
		if (may.has('console.read')) list.push([`${at}/console`, 'Console']);
		if (may.has('file.read'))
			list.push(
				// A vanilla server takes neither.
				...(TAKES[s.loader]
					? [[`${at}/content`, TAKES[s.loader]!.type === 'mod' ? 'Mods' : 'Plugins'] as [string, string]]
					: []),
				[`${at}/files`, 'Files']
			);
		if (may.has('startup')) list.push([`${at}/game`, 'Game settings']);
		if (may.has('backup.create')) list.push([`${at}/snapshots`, 'Snapshots']);
		list.push([`${at}/page`, 'Public page']);
		if (may.has('members')) list.push([`${at}/members`, 'Members']);
		return [...list, [`${at}/settings`, 'Settings'] as [string, string]];
	});
</script>

<Head title={s.name} />

<div class="stack">
	{#key settling}<span hidden {@attach watch(settling ? 3 : 10)}></span>{/key}
	<HostHead id={s.id} name={s.name} status={s.status} loader={s.loader} back="/servers" {tabs}>
		{#snippet facts()}
			<span>{software(s)}</span>
			{#if s.country}<span><Flag code={s.country} />{whereabouts(s.country)}</span>{/if}
			<span>
				<Icon name={s.relay ? 'link' : 'globe'} />{s.relay ? 'Through the relay' : `Port ${s.port}`}
			</span>
			{#if data.node}<span><Icon name="client" />{data.node.name}</span>{/if}
		{/snippet}
		{#snippet actions()}
			{#if may.has('power')}
				{#if up}
					<button onclick={() => power('restart')} disabled={s.status === 'stopping'}>
						<Icon name="history" />Restart
					</button>
					{#if s.status === 'stopping'}
						<button class="danger" onclick={() => power('kill')}><Icon name="stop" />Force stop</button>
					{:else}
						<button onclick={() => power('stop')}><Icon name="stop" />Stop</button>
					{/if}
				{:else}
					<button class="primary" disabled={s.status === 'installing'} onclick={() => power('start')}>
						<Icon name="play" />Start
					</button>
				{/if}
			{/if}
		{/snippet}
	</HostHead>
	{#if s.error}<div role="alert"><Notice tone="bad"><p>{s.error}</p></Notice></div>{/if}
	{@render children()}
</div>
