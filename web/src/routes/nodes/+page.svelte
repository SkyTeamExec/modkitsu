<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Finder from '#lib/components/Finder.svelte';
	import Flag from '#lib/components/Flag.svelte';
	import Head from '#lib/components/Head.svelte';
	import HostCard from '#lib/components/HostCard.svelte';
	import HostCards from '#lib/components/HostCards.svelte';
	import HostsHead from '#lib/components/HostsHead.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Pill from '#lib/components/Pill.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { now } from '#lib/beats.svelte.ts';
	import { ONLINE_FILTER, send, size, watch, whereabouts } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let command = $state('');
	let known = $state(0);
	let limit = $derived(data.plan.limits.nodes);
	let have = $derived(data.plan.usage?.nodes ?? data.nodes.length);
	/** A handful is found at a glance. */
	let many = $derived(
		!!data.next || data.nodes.length > 6 || ['q', 'online'].some((key) => page.url.searchParams.has(key))
	);
	// The dialog closes by itself once the new node shows up.
	$effect(() => {
		if (command && have > known) {
			command = '';
			toast('The node is connected.');
		}
	});

	async function add() {
		known = have;
		const answer = await send<{ command: string }>(data.csrf, 'POST', '/v1/nodes/enrollments');
		if (answer.ok) command = answer.data.command;
	}
	// The list of servers leads here with it.
	onMount(() => {
		if (!page.url.searchParams.has('add')) return;
		void goto('/nodes', { replaceState: true, reset: false });
		if (data.twoFactor) void add();
	});
	const mb = (n: number | undefined) => size((n ?? 0) * 2 ** 20);
</script>

<Head title="Your nodes" />

<div class="stack" {@attach watch(command ? 3 : 15)}>
	<HostsHead
		title="Your nodes"
		lead={limit === undefined
			? `${data.plan.name} plan`
			: `${data.plan.name} plan: ${have} of ${limit} ${limit === 1 ? 'node' : 'nodes'} in use`}
	>
		{#if data.twoFactor && have}
			<button class="primary" onclick={add}><Icon name="plus" />Add a node</button>
		{/if}
	</HostsHead>
	{#if !data.twoFactor}<TwoFactor />{/if}

	{#if many}<Finder label="Name or place of a node" filters={[ONLINE_FILTER]} />{/if}
	{#if data.nodes.length}
		<HostCards>
			{#each data.nodes.map(now) as n (n.id)}
				{const usage = $derived(n.online ? n.usage : null)}
				{const disk = $derived((usage?.disk_total_mb ?? 0) - (usage?.disk_free_mb ?? 0))}
				<HostCard
					id={n.id}
					href="/nodes/{n.id}"
					name={n.name}
					status={n.online ? 'online' : 'offline'}
					meters={[
						{
							label: 'Processor',
							value: usage?.cpu_percent ?? 0,
							max: 100,
							say: usage ? `${Math.round(usage.cpu_percent ?? 0)}%` : 'Not known'
						},
						{
							label: 'Memory',
							value: usage?.memory_used_mb ?? 0,
							max: n.info?.memory_mb || 1,
							say: usage ? `${mb(usage.memory_used_mb)} of ${mb(n.info?.memory_mb)}` : 'Not known'
						},
						{
							label: 'Storage',
							value: disk,
							max: usage?.disk_total_mb || 1,
							say: usage ? `${mb(disk)} of ${mb(usage.disk_total_mb)}` : 'Not known'
						}
					]}
				>
					{#snippet facts()}
						{#if n.country}<Pill><Flag code={n.country} />{whereabouts(n.country)}</Pill>{/if}
						<Pill><Icon name="server" />{n.servers} {n.servers === 1 ? 'server' : 'servers'}</Pill>
						{#if n.info?.os}<Pill>{n.info.os}</Pill>{/if}
						{#if n.update?.command}<Pill><Icon name="download" />Update the agent</Pill>{/if}
						{#if n.maintenance}<Pill><Icon name="settings" />Maintenance</Pill>{/if}
					{/snippet}
				</HostCard>
			{/each}
		</HostCards>
		<Pages next={data.next} />
	{:else if have}
		<EmptyState title="No node like that"><p>Try less of the name.</p></EmptyState>
	{:else}
		<EmptyState title="Add your first node">
			<p>
				A node is a Linux machine of yours that runs servers: a VPS, a computer at home, or WSL on Windows.
				You run one command on it. It needs no open port for that, as it connects to ModKitsu by itself.
			</p>
			{#if data.twoFactor}
				<button class="primary" onclick={add}><Icon name="plus" />Add a node</button>
			{/if}
		</EmptyState>
	{/if}
</div>

<div class="dialog">
	<Dialog bind:open={() => !!command, (v) => !v && (command = '')} title="Add a node">
		<div class="stack">
			<p>Run this on the machine, as a user who may use sudo. It works once, for a few minutes.</p>
			<pre>{command}</pre>
			<div class="answers">
				<p role="status" class="muted">Waiting for the machine to connect…</p>
				<Copy text={command} what="Command" label="Copy the command" />
			</div>
		</div>
	</Dialog>
</div>

<style>
	.dialog {
		--dialog: 44rem;
	}
	pre {
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
		white-space: pre-wrap;
		word-break: break-all;
	}
	.answers {
		align-items: center;
		justify-content: space-between;
	}
</style>
