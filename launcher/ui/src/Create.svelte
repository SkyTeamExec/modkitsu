<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { api, type Loader } from './api.ts';
	import { act, go, keep } from './state.svelte.ts';
	import VersionFields from './VersionFields.svelte';
	import { what } from './words.ts';
	let { open = $bindable() }: { open: boolean } = $props();

	let name = $state('');
	let game = $state('');
	let loader = $state<Loader>('vanilla');
	let build = $state<string | null>(null);
	let ready = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		const asked = { name: name.trim() || what({ game, loader }), game, loader, build };
		open = false;
		const made = await act('create', () => api.create(asked));
		if (!made) return;
		keep(made);
		go({ page: 'instance', id: made.id });
		const done = await act(`install ${made.id}`, () => api.install({ id: made.id, repair: false }));
		if (done) keep(done);
	}
</script>

<div class="size">
	<Dialog bind:open title="New instance">
		<form class="stack" onsubmit={submit}>
			<Field label="Name" hint="Leave it empty and it is named after its version.">
				{#snippet control(own)}
					<input bind:value={name} maxlength="80" placeholder={game && what({ game, loader })} {...own} />
				{/snippet}
			</Field>
			<VersionFields bind:game bind:loader bind:build bind:ready />
			<div class="answers">
				<button type="button" onclick={() => (open = false)}>Cancel</button>
				<button class="primary" disabled={!ready}>Create</button>
			</div>
		</form>
	</Dialog>
</div>

<style>
	.size {
		display: contents;
		--dialog: 36rem;
	}
	form {
		gap: 1.1rem;
	}
</style>
