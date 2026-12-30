<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Status from '#lib/components/Status.svelte';
	import { change, watch } from '#lib/fleet.ts';

	let { data } = $props();
</script>

<Head title="Your servers" />

<div class="stack" {@attach watch(10)}>
	<div class="row head">
		<h1>Your servers</h1>
		{#if !data.closed}
			<div class="row">
				<a class="button" href="/nodes">Nodes</a>
				<a class="button primary" href="/servers/new"><Icon name="plus" />New server</a>
			</div>
		{/if}
	</div>

	{#each data.invitations as i (i.id)}
		<div class="row panel">
			<p>You are invited as {i.role} of the {i.scope} <strong>{i.name}</strong>.</p>
			<button
				class="primary"
				onclick={() => change(data.csrf, 'POST', `/v1/me/server-invitations/${i.id}/accept`)}
			>
				Accept
			</button>
			<button onclick={() => change(data.csrf, 'DELETE', `/v1/me/server-invitations/${i.id}`)}>
				Decline
			</button>
		</div>
	{/each}

	{#if data.closed}
		<EmptyState title="Server hosting is not open yet">
			<p>Running your own servers from ModKitsu will be switched on later.</p>
		</EmptyState>
	{:else if !data.servers.length}
		<EmptyState title="No server yet">
			<p>A server runs on your own machine. Add the machine as a node first, then make a server on it.</p>
			<a class="button" href="/nodes">Add a node</a>
		</EmptyState>
	{:else}
		<ul class="stack">
			{#each data.servers as s (s.id)}
				<li class="row panel">
					<div class="grow">
						<h2><a class="title" href="/servers/{s.id}">{s.name}</a></h2>
						<p class="muted">
							{s.loader}
							{s.game_version}, port {s.port}, {s.status === 'running'
								? `${s.memory_used_mb} of `
								: ''}{s.memory_mb} MB
						</p>
					</div>
					<Status status={s.status} />
					{#if s.permissions?.includes('power')}
						{const up = $derived(['starting', 'running'].includes(s.status))}
						<button
							disabled={!up && !['stopped', 'crashed'].includes(s.status)}
							onclick={() =>
								change(data.csrf, 'POST', `/v1/servers/${s.id}/power`, { action: up ? 'stop' : 'start' })}
						>
							<Icon name={up ? 'stop' : 'play'} />{up ? 'Stop' : 'Start'}
							<span class="visually-hidden">{s.name}</span>
						</button>
					{/if}
				</li>
			{/each}
		</ul>
		{#if data.next}<a class="button" href="?cursor={data.next}">Older servers</a>{/if}
	{/if}
</div>

<style>
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		justify-content: space-between;
	}
	/* The whole row opens the server. */
	li a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	/* Above the link that covers the row. */
	li button {
		position: relative;
		z-index: 1;
	}
	.grow {
		flex: 1;
		min-width: 0;
	}
</style>
