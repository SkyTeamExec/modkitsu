<script lang="ts">
	import Cards from '#web/lib/components/Cards.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance, type Source } from './api.ts';
	import { act } from './state.svelte.ts';
	let { open = $bindable(), instance }: { open: boolean; instance: Instance } = $props();
	let version = $state('1.0.0');

	async function submit(e: SubmitEvent & { currentTarget: HTMLFormElement }) {
		e.preventDefault();
		const source = new FormData(e.currentTarget).get('format') as Source;
		open = false;
		const path = await act('export', () => api.export({ id: instance.id, source, version }));
		if (path) toast(`Saved as ${path}`);
	}
</script>

<div class="size">
	<Dialog bind:open title="Export {instance.name}">
		<form class="stack" onsubmit={submit}>
			<p>
				What is switched on goes in, with the settings of the mods. Worlds, logs and your own options stay
				here.
			</p>
			<Cards
				name="format"
				legend="For whom"
				value="modrinth"
				options={[
					{
						value: 'modrinth',
						label: 'Any launcher (.mrpack)',
						icon: 'modpack',
						about: 'Files that are not from Modrinth are put into the pack.'
					},
					{
						value: 'modkitsu',
						label: 'To upload to ModKitsu',
						icon: 'fox',
						about: 'Takes only files that are on ModKitsu.'
					}
				]}
			/>
			<Field label="Version">
				{#snippet control(own)}<input bind:value={version} maxlength="32" required {...own} />{/snippet}
			</Field>
			<div class="answers">
				<button type="button" onclick={() => (open = false)}>Cancel</button>
				<button class="primary">Choose where to save</button>
			</div>
		</form>
	</Dialog>
</div>

<style>
	.size {
		display: contents;
		--dialog: 34rem;
	}
</style>
