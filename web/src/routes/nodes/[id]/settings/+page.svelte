<script lang="ts">
	import { goto } from '$app/navigation';
	import Danger from '#lib/components/Danger.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { change, send } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let n = $derived(data.node);
	let removing = $state(false);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const body = {
			name: form.get('name'),
			location: form.get('location'),
			maintenance: form.get('maintenance') === 'on',
			auto_update: form.get('auto_update') === 'on'
		};
		if (await change(data.csrf, 'PATCH', `/v1/nodes/${n.id}`, body)) toast('Saved');
	}
</script>

<div class="stack">
	{#key n.id}
		<form class="panel" onsubmit={save}>
			<h2>Node</h2>
			<div class="pair">
				<Field label="Name">
					{#snippet control(props)}
						<input name="name" required maxlength="60" value={n.name} {...props} />
					{/snippet}
				</Field>
				<Field label="Place" hint="Only for you, for example: home, or a data centre.">
					{#snippet control(props)}
						<input name="location" maxlength="60" value={n.location} {...props} />
					{/snippet}
				</Field>
			</div>
			<label>
				<span>
					<strong>Maintenance</strong>
					<span class="muted">No server can be made or started here. Those that run keep running.</span>
				</span>
				<input type="checkbox" role="switch" name="maintenance" checked={n.maintenance} />
			</label>
			<label>
				<span>
					<strong>Update the agent automatically</strong>
					<span class="muted">
						As soon as there is a newer one. Off: you press Update on the overview. Servers and players are
						not interrupted.
					</span>
				</span>
				<input type="checkbox" role="switch" name="auto_update" checked={n.auto_update} />
			</label>
			<div class="row"><button class="primary">Save changes</button></div>
		</form>
	{/key}
	{#if data.twoFactor}
		<Danger
			title="Remove this node"
			lead="ModKitsu forgets the machine and its servers."
			points={[
				'You can no longer control its servers from here',
				'Servers that run keep running, and their files stay on the machine',
				'To remove the agent there, run the installer again with --uninstall'
			]}
		>
			<button class="destroy" onclick={() => (removing = true)}><Icon name="trash" />Remove the node</button>
		</Danger>
	{:else}
		<TwoFactor />
	{/if}
</div>

<div class="small">
	<Dialog bind:open={removing} title="Remove {n.name}?">
		<div class="stack">
			<p>ModKitsu forgets the node and its servers. Nothing on the machine is deleted.</p>
			<div class="answers">
				<button onclick={() => (removing = false)}>Keep it</button>
				<button
					class="destroy"
					onclick={async () => (await send(data.csrf, 'DELETE', `/v1/nodes/${n.id}`)).ok && goto('/nodes')}
				>
					Remove
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	form {
		display: grid;
		gap: 1.25rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
		gap: 1rem 1.25rem;
	}
	form > label {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1.5rem;
		cursor: pointer;
	}
	strong {
		display: block;
		font-weight: 500;
	}
	label input {
		flex: none;
	}
	.muted {
		font-size: var(--small);
	}
	.small {
		--dialog: 30rem;
	}
</style>
