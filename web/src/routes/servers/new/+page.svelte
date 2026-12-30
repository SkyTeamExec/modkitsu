<script lang="ts">
	import { goto } from '$app/navigation';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import { send } from '#lib/fleet.ts';

	let { data } = $props();
	let ready = $derived(data.nodes.filter((n) => n.online && !n.maintenance));
	let chosen = $state('');
	let node = $derived(ready.find((n) => n.id === chosen) ?? ready[0]);
	let busy = $state(false);

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		busy = true;
		const answer = await send<{ id: string }>(data.csrf, 'POST', '/v1/servers', {
			node_id: node!.id,
			name: form.get('name'),
			loader: data.loader,
			game_version: form.get('version'),
			runtime: form.get('runtime'),
			memory_mb: Number(form.get('memory')),
			port: Number(form.get('port')),
			eula: form.get('eula') === 'on'
		});
		busy = false;
		if (answer.ok) await goto(`/servers/${answer.data.id}`);
	}
</script>

<Head title="New server" />

<div class="stack">
	<h1>New server</h1>
	{#if !ready.length}
		<EmptyState title="No node is ready">
			<p>A server needs one of your nodes to be online and not in maintenance.</p>
			<a class="button primary" href="/nodes">Go to your nodes</a>
		</EmptyState>
	{:else}
		<form method="GET" class="row panel">
			<Field label="Server software">
				{#snippet control(props)}
					<select
						name="loader"
						{...props}
						onchange={(e) => goto(`?loader=${e.currentTarget.value}`, { replaceState: true, reset: false })}
					>
						{#each data.loaders as l (l.id)}<option value={l.id} selected={l.id === data.loader}>
								{l.name}
							</option>{/each}
					</select>
				{/snippet}
			</Field>
		</form>
		<form class="stack panel" onsubmit={create}>
			<Field label="Name">
				{#snippet control(props)}<input name="name" required maxlength="60" {...props} />{/snippet}
			</Field>
			<Field label="Game version">
				{#snippet control(props)}
					<select name="version" {...props}>
						{#each data.versions as v (v)}<option>{v}</option>{/each}
					</select>
				{/snippet}
			</Field>
			<Field label="Node">
				{#snippet control(props)}
					<select {...props} onchange={(e) => (chosen = e.currentTarget.value)}>
						{#each ready as n (n.id)}<option value={n.id}>{n.name}</option>{/each}
					</select>
				{/snippet}
			</Field>
			<Field label="Runtime" hint="How the server is kept apart from the rest of the node.">
				{#snippet control(props)}
					<select name="runtime" {...props}>
						{#each node?.info?.runtimes ?? [] as r (r)}<option>{r}</option>{/each}
					</select>
				{/snippet}
			</Field>
			<Field label="Memory (MB)" hint="The node has {node?.info?.memory_mb} MB.">
				{#snippet control(props)}
					<input
						name="memory"
						type="number"
						required
						min="512"
						max={node?.info?.memory_mb}
						step="256"
						value="2048"
						{...props}
					/>
				{/snippet}
			</Field>
			<Field label="Port">
				{#snippet control(props)}<input
						name="port"
						type="number"
						required
						min="1024"
						max="65535"
						value="25565"
						{...props}
					/>{/snippet}
			</Field>
			<label class="row">
				<input type="checkbox" name="eula" required />
				<span>
					I accept the <a href="https://aka.ms/MinecraftEULA" rel="noopener" target="_blank">
						Minecraft EULA
					</a>.
				</span>
			</label>
			<div class="row">
				<button class="primary" disabled={busy}>{busy ? 'Making the server…' : 'Make the server'}</button>
			</div>
		</form>
	{/if}
</div>
