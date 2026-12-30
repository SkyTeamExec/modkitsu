<script lang="ts">
	import { goto } from '$app/navigation';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import HostIcon from '#lib/components/HostIcon.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Memory from '#lib/components/Memory.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Select from '#lib/components/Select.svelte';
	import { send, size } from '#lib/fleet.ts';

	let { data } = $props();
	const ABOUT: Record<string, string> = {
		paper: 'Fast, takes plugins',
		fabric: 'Takes mods',
		vanilla: 'The game as it is'
	};
	const RUNTIMES: Record<string, string> = {
		native: 'Directly on the machine (systemd)',
		podman: 'In a Podman container',
		docker: 'In a Docker container'
	};
	let ready = $derived(data.nodes.filter((n) => n.online && !n.maintenance));
	let chosen = $state('');
	let node = $derived(ready.find((n) => n.id === chosen) ?? ready[0]);
	let most = $derived(
		Math.min(node?.info?.memory_mb ?? 4096, data.plan.limits.memory_per_server_mb ?? Infinity)
	);
	let port = $derived.by(() => {
		let free = 25565;
		while (node?.ports.includes(free)) free++;
		return free;
	});
	let full = $derived((data.plan.usage?.servers ?? 0) >= (data.plan.limits.servers ?? Infinity));
	let relay = $state(false);
	let busy = $state(false);

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		busy = true;
		const answer = await send<{ id: string }>(data.csrf, 'POST', '/v1/servers', {
			node_id: node!.id,
			name: form.get('name'),
			loader: data.software,
			game_version: form.get('version'),
			runtime: form.get('runtime'),
			memory_mb: Number(form.get('memory')),
			port: Number(form.get('port')),
			relay,
			eula: form.get('eula') === 'on'
		});
		busy = false;
		if (answer.ok) await goto(`/servers/${answer.data.id}`);
	}
</script>

<Head title="New server" />

<div class="stack page">
	<div class="stack top">
		<div class="row"><a class="button back" href="/servers"><Icon name="left" />Back</a></div>
		<h1>New server</h1>
	</div>
	{#if !ready.length}
		<EmptyState title="No node is ready">
			<p>A server needs one of your nodes to be online and not in maintenance.</p>
			<a class="button primary" href="/nodes">Go to your nodes</a>
		</EmptyState>
	{:else}
		{#if full}
			<Notice>
				<p>
					Your {data.plan.name} plan allows {data.plan.limits.servers} servers, and you have that many. Delete one
					first to make another.
				</p>
			</Notice>
		{/if}
		<form class="stack" onsubmit={create}>
			<section class="panel stack" aria-labelledby="what">
				<h2 id="what">What it runs</h2>
				<fieldset class="tiles">
					<legend>Software</legend>
					{#each data.choices as l (l.id)}
						<label>
							<input
								type="radio"
								name="loader"
								value={l.id}
								checked={l.id === data.software}
								onchange={() => goto(`?loader=${l.id}`, { replaceState: true, reset: false })}
							/>
							<HostIcon loader={l.id} />
							<span><strong>{l.name}</strong><span class="muted">{ABOUT[l.id]}</span></span>
						</label>
					{/each}
				</fieldset>
				<div class="pair">
					<Field label="Name">
						{#snippet control(props)}
							<input name="name" required maxlength="60" autocomplete="off" {...props} />
						{/snippet}
					</Field>
					<Field label="Game version">
						{#snippet control(props)}
							{#key data.software}
								<Select
									name="version"
									label="Game version"
									value={data.versions[0]}
									options={data.versions.map((v) => ({ value: v, label: v }))}
									{...props}
								/>
							{/key}
						{/snippet}
					</Field>
				</div>
			</section>

			<section class="panel stack" aria-labelledby="where">
				<h2 id="where">Where it runs</h2>
				<fieldset class="tiles">
					<legend>Node</legend>
					{#each ready as n (n.id)}
						<label>
							<input
								type="radio"
								name="node"
								value={n.id}
								checked={n.id === node?.id}
								onchange={() => (chosen = n.id)}
							/>
							<HostIcon />
							<span>
								<strong>{n.name}</strong>
								<span class="muted">
									{n.info?.cpus} CPUs, {size((n.info?.memory_mb ?? 0) * 2 ** 20)} memory
								</span>
							</span>
						</label>
					{/each}
				</fieldset>
				{#key node?.id}
					<Memory
						max={most}
						hint={most < (node?.info?.memory_mb ?? 0)
							? `Your ${data.plan.name} plan allows ${size(most * 2 ** 20)} for one server.`
							: 'Leave some for the machine itself.'}
					/>
				{/key}
			</section>

			<section class="panel stack" aria-labelledby="join">
				<h2 id="join">How players join</h2>
				<fieldset class="tiles">
					<legend class="visually-hidden">How players join</legend>
					<label>
						<input type="radio" name="way" checked={!relay} onchange={() => (relay = false)} />
						<span class="sign"><Icon name="globe" /></span>
						<span>
							<strong>With an address</strong>
							<span class="muted">Any launcher. You open a port on the machine.</span>
						</span>
					</label>
					<label>
						<input type="radio" name="way" checked={relay} onchange={() => (relay = true)} />
						<span class="sign"><Icon name="link" /></span>
						<span>
							<strong>Through the relay</strong>
							<span class="muted">No open port. People you invite join with the ModKitsu launcher.</span>
						</span>
					</label>
				</fieldset>
				<details>
					<summary>More options</summary>
					<div class="pair more">
						{#key node?.id}
							<Field label="Kept apart by" hint="How the server is separated from the rest of the machine.">
								{#snippet control(props)}
									<select name="runtime" {...props}>
										{#each node?.info?.runtimes ?? [] as r (r)}
											<option value={r}>{RUNTIMES[r] ?? r}</option>
										{/each}
									</select>
								{/snippet}
							</Field>
							<Field
								label="Port"
								hint={relay ? 'Only used inside the machine.' : 'Players need it when it is not 25565.'}
							>
								{#snippet control(props)}
									<input name="port" type="number" required min="1024" max="65535" value={port} {...props} />
								{/snippet}
							</Field>
						{/key}
					</div>
				</details>
			</section>

			<div class="panel finish">
				<label class="choice">
					<input type="checkbox" name="eula" required />
					<span>
						I accept the <a href="https://aka.ms/MinecraftEULA" rel="noopener" target="_blank">
							Minecraft EULA
						</a>.
					</span>
				</label>
				<button class="primary" disabled={busy || full}>
					{busy ? 'Making the server…' : 'Make the server'}
				</button>
			</div>
		</form>
	{/if}
</div>

<style>
	.page {
		max-width: 56rem;
		width: 100%;
		margin-inline: auto;
	}
	.top {
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.panel.stack {
		gap: 1.25rem;
	}
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(15rem, 100%), 1fr));
		gap: 0.75rem;
	}
	legend {
		margin-bottom: 0.5rem;
		font-size: var(--small);
		font-weight: 500;
	}
	.tiles label {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.9rem;
		padding: 0.85rem;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius-lg);
		cursor: pointer;
	}
	.tiles label:hover {
		background: var(--hover);
	}
	.tiles label:has(:checked) {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	.tiles label:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	.tiles input {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	.tiles strong,
	.tiles .muted {
		display: block;
	}
	.tiles .muted {
		font-size: var(--small);
	}
	.sign {
		display: grid;
		flex: none;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: var(--radius);
		background: var(--ground);
		font-size: 1.4rem;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
		gap: 1rem;
	}
	summary {
		width: max-content;
		color: var(--link);
	}
	.more {
		padding-top: 1rem;
	}
	.finish {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 1rem 1.5rem;
	}
</style>
