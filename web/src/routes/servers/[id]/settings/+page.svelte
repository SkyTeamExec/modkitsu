<script lang="ts">
	import { goto } from '$app/navigation';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { change, send } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let s = $derived(data.server);
	let may = $derived(new Set(s.permissions ?? []));
	let asked = $state<'delete' | 'reinstall' | null>(null);
	const MANAGED = ['server-port', 'server-ip', 'enable-rcon', 'rcon.port', 'rcon.password', 'query.port'];

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const properties = { ...s.properties };
		for (const key of ['motd', 'max-players', 'difficulty', 'gamemode', 'white-list', 'online-mode']) {
			const value = String(form.get(key) ?? '');
			if (value) properties[key] = value;
			else delete properties[key];
		}
		for (const key of MANAGED) delete properties[key];
		const done = await change(data.csrf, 'PATCH', `/v1/servers/${s.id}`, {
			name: form.get('name'),
			memory_mb: Number(form.get('memory')),
			auto_restart: form.get('auto') === 'on',
			properties
		});
		if (done) toast('Saved. Restart the server to use the new settings.');
	}

	async function confirm() {
		if (asked === 'delete') {
			if ((await send(data.csrf, 'DELETE', `/v1/servers/${s.id}`)).ok) await goto('/servers');
		} else if (await change(data.csrf, 'POST', `/v1/servers/${s.id}/reinstall`)) asked = null;
	}
</script>

{#snippet choice(key: string, label: string, options: [string, string][])}
	<Field {label}>
		{#snippet control(props)}
			<select name={key} {...props}>
				<option value="">The default of the game</option>
				{#each options as [value, text] (value)}<option {value} selected={s.properties[key] === value}>
						{text}
					</option>{/each}
			</select>
		{/snippet}
	</Field>
{/snippet}

<section class="stack" aria-labelledby="settings">
	<h2 id="settings">Settings</h2>
	{#if may.has('startup')}
		{#key s.id}
			<form class="stack panel" onsubmit={save}>
				<Field label="Name">
					{#snippet control(props)}<input
							name="name"
							required
							maxlength="60"
							value={s.name}
							{...props}
						/>{/snippet}
				</Field>
				<Field label="Memory (MB)">
					{#snippet control(props)}<input
							name="memory"
							type="number"
							min="512"
							step="256"
							required
							value={s.memory_mb}
							{...props}
						/>{/snippet}
				</Field>
				<Field label="Message of the day" hint="What players see in their server list.">
					{#snippet control(props)}<input
							name="motd"
							maxlength="120"
							value={s.properties.motd ?? ''}
							{...props}
						/>{/snippet}
				</Field>
				<Field label="Most players at once">
					{#snippet control(props)}<input
							name="max-players"
							type="number"
							min="1"
							max="1000"
							value={s.properties['max-players'] ?? ''}
							{...props}
						/>{/snippet}
				</Field>
				{@render choice('difficulty', 'Difficulty', [
					['peaceful', 'Peaceful'],
					['easy', 'Easy'],
					['normal', 'Normal'],
					['hard', 'Hard']
				])}
				{@render choice('gamemode', 'Game mode', [
					['survival', 'Survival'],
					['creative', 'Creative'],
					['adventure', 'Adventure'],
					['spectator', 'Spectator']
				])}
				{@render choice('white-list', 'Who may join', [
					['true', 'Only players on the whitelist'],
					['false', 'Anyone who has the address']
				])}
				{@render choice('online-mode', 'Account check', [
					['true', 'Only accounts verified by Mojang'],
					['false', 'No check: anyone can use any name']
				])}
				<label class="row">
					<input type="checkbox" name="auto" checked={s.auto_restart} />
					<span>Start again after a crash</span>
				</label>
				<div class="row"><button class="primary">Save</button></div>
			</form>
		{/key}
		<p class="muted">
			Every other setting is in server.properties under Files. ModKitsu keeps the port itself and leaves RCON
			off.
		</p>
	{:else}
		<p class="muted">Your role does not allow changing settings.</p>
	{/if}

	{#if may.has('startup') || may.has('server.delete')}
		<div class="stack panel">
			<h3>Reinstall and delete</h3>
			{#if !data.twoFactor}
				<TwoFactor />
			{:else}
				<div class="row">
					{#if may.has('startup')}<button onclick={() => (asked = 'reinstall')}>Reinstall</button>{/if}
					{#if may.has('server.delete')}<button class="danger" onclick={() => (asked = 'delete')}>
							Delete the server
						</button>{/if}
				</div>
			{/if}
		</div>
	{/if}
	{#if s.owner_id !== data.me}
		<div class="row">
			<button
				onclick={async () =>
					(await send(data.csrf, 'DELETE', `/v1/servers/${s.id}/members/${data.me}`)).ok && goto('/servers')}
			>
				Leave this server
			</button>
		</div>
	{/if}
</section>

<Dialog
	bind:open={() => !!asked, (v) => !v && (asked = null)}
	title={asked === 'delete' ? `Delete ${s.name}?` : `Reinstall ${s.name}?`}
>
	<div class="stack">
		<p>
			{asked === 'delete'
				? 'The world and every file of this server are removed from the node. This cannot be undone.'
				: 'The server software is downloaded and put in place again. Your world and files stay.'}
		</p>
		<div class="row">
			<button class={asked === 'delete' ? 'danger' : 'primary'} onclick={confirm}>
				{asked === 'delete' ? 'Delete for good' : 'Reinstall'}
			</button>
			<button onclick={() => (asked = null)}>Cancel</button>
		</div>
	</div>
</Dialog>
