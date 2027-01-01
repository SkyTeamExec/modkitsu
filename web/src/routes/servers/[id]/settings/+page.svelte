<script lang="ts">
	import { goto } from '$app/navigation';
	import Danger from '#lib/components/Danger.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Resources from '#lib/components/Resources.svelte';
	import Select from '#lib/components/Select.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { change, send, software } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let s = $derived(data.server);
	let may = $derived(new Set(s.permissions ?? []));
	/** What is free and what it has already. A shared disk only counts for what is on it. */
	let most = $derived.by(() => {
		const free = data.node?.allocated.free;
		return (
			free && {
				memory_mb: free.memory_mb + s.memory_mb,
				cpu_percent: free.cpu_percent + s.cpu_percent,
				disk_mb: free.disk_mb + Math.max(s.disk_mb, s.disk_used_mb)
			}
		);
	});
	let asked = $state<'delete' | 'reinstall' | null>(null);
	let picked = $state('');
	let version = $derived(picked || s.game_version);
	// The newest is first. The game cannot read a world that a newer version has opened.
	let older = $derived(data.versions.indexOf(version) > data.versions.indexOf(s.game_version));
	let copied = $state(false);
	let up = $derived(['starting', 'running', 'stopping'].includes(s.status));
	let held = $derived(version !== s.game_version && (up || (older && !copied)));
	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const done = await change(data.csrf, 'PATCH', `/v1/servers/${s.id}`, {
			name: form.get('name'),
			memory_mb: Number(form.get('memory')),
			...(most && { cpu_percent: Number(form.get('cpu')), disk_mb: Number(form.get('disk')) }),
			auto_restart: form.get('auto') === 'on',
			relay: form.get('relay') === 'on'
		});
		if (done) toast('Saved. Restart the server to use the new settings.');
	}

	async function confirm() {
		if (asked === 'delete') {
			if ((await send(data.csrf, 'DELETE', `/v1/servers/${s.id}`)).ok) await goto('/servers');
		} else if (await change(data.csrf, 'POST', `/v1/servers/${s.id}/reinstall`, { game_version: version })) {
			asked = null;
			toast(`Installing ${software({ ...s, game_version: version })}`);
		}
	}
</script>

<div class="stack">
	{#if may.has('startup')}
		{#key s.id}
			<form class="stack" onsubmit={save}>
				<section class="panel" aria-labelledby="machine">
					<h2 id="machine">Server</h2>
					<Field label="Name">
						{#snippet control(props)}
							<input name="name" required maxlength="60" value={s.name} {...props} />
						{/snippet}
					</Field>
					<Resources value={s} max={most} hint="These count from the next start." />
					<label class="switch">
						<span><strong>Start again after a crash</strong></span>
						<input type="checkbox" role="switch" name="auto" checked={s.auto_restart} />
					</label>
					<label class="switch">
						<span>
							<strong>Players join through the relay</strong>
							<span class="muted">
								No port is open on the node, and only people you invite can join, with the ModKitsu launcher.
							</span>
						</span>
						<input type="checkbox" role="switch" name="relay" checked={s.relay} />
					</label>
				</section>
				<div class="row"><button class="primary">Save changes</button></div>
			</form>
		{/key}
		<section class="panel aside" aria-labelledby="again">
			<div>
				<h2 id="again">Version</h2>
				<p class="muted">
					{software(s)}{s.build && `, build ${s.build}`}. Get the newest build, or move to another version of
					Minecraft. Your world and files stay.
				</p>
			</div>
			{#if data.twoFactor}
				<button
					onclick={() => {
						picked = '';
						copied = false;
						asked = 'reinstall';
					}}
				>
					<Icon name="download" />Change version
				</button>
			{/if}
		</section>
	{:else}
		<p class="muted">Your role does not allow changing settings.</p>
	{/if}

	{#if s.owner_id !== data.me}
		<section class="panel aside" aria-labelledby="leave">
			<div>
				<h2 id="leave">Leave</h2>
				<p class="muted">You lose access until someone invites you again.</p>
			</div>
			<button
				class="danger"
				onclick={async () =>
					(await send(data.csrf, 'DELETE', `/v1/servers/${s.id}/members/${data.me}`)).ok && goto('/servers')}
			>
				<Icon name="leave" />Leave this server
			</button>
		</section>
	{/if}

	{#if (may.has('startup') || may.has('server.delete')) && !data.twoFactor}<TwoFactor />{/if}
	{#if may.has('server.delete') && data.twoFactor}
		<Danger
			title="Delete this server"
			lead="This cannot be undone."
			points={[
				'The world, every file and all snapshots are removed from the node',
				'Members lose their access'
			]}
		>
			<button class="destroy" onclick={() => (asked = 'delete')}>
				<Icon name="trash" />Delete the server
			</button>
		</Danger>
	{/if}
</div>

<div class="small">
	<Dialog
		bind:open={() => !!asked, (v) => !v && (asked = null)}
		title={asked === 'delete' ? `Delete ${s.name}?` : `Version of ${s.name}`}
	>
		<div class="stack">
			{#if asked === 'delete'}
				<p>
					The world, every file and all snapshots of this server are removed from the node. This cannot be
					undone.
				</p>
			{:else}
				<Field label="Minecraft version" hint="The newest build for it is downloaded and put in place.">
					{#snippet control(props)}
						<div onchange={(e) => (picked = (e.target as HTMLSelectElement).value)}>
							<Select
								name="version"
								label="Minecraft version"
								value={version}
								options={data.versions.map((v) => ({
									value: v,
									label: v === s.game_version ? `${v} (now)` : v
								}))}
								{...props}
							/>
						</div>
					{/snippet}
				</Field>
				{#if version !== s.game_version}
					{#if up}
						<Notice><p>Stop the server first. Its version cannot change while it runs.</p></Notice>
					{:else if older}
						<Notice tone="bad">
							<p>This is an older version. It may not open your world, or may damage it.</p>
						</Notice>
						<label class="check">
							<input type="checkbox" bind:checked={copied} />I have a copy of the world
						</label>
					{:else}
						<Notice>
							<p>
								The world is converted at the next start and cannot go back. Make a snapshot first, and check
								that your plugins or mods support {version}.
							</p>
						</Notice>
					{/if}
				{/if}
			{/if}
			<div class="answers">
				<button onclick={() => (asked = null)}>Cancel</button>
				<button
					class={asked === 'delete' ? 'destroy' : 'primary'}
					disabled={asked === 'reinstall' && held}
					onclick={confirm}
				>
					{asked === 'delete' ? 'Delete for good' : `Install ${version}`}
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	section {
		display: grid;
		gap: 1.25rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.switch {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1.5rem;
		cursor: pointer;
	}
	.check {
		display: flex;
		align-items: center;
		gap: 0.625rem;
	}
	.switch strong {
		display: block;
		font-weight: 500;
	}
	.switch input {
		flex: none;
	}
	.muted {
		font-size: var(--small);
	}
	.aside {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
	}
	.small {
		--dialog: 30rem;
	}
</style>
