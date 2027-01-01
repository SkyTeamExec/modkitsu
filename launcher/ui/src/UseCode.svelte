<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { api, type Offer, type Shared } from './api.ts';
	import { act, app, go, keep } from './state.svelte.ts';
	import { what } from './words.ts';
	let { open = $bindable() }: { open: boolean } = $props();
	let code = $state('');
	let offer = $state<Offer>();
	/** The caller's own, from other computers. */
	let mine = $state<Shared[]>([]);
	$effect(() => {
		if (open && app.me) act('codes', async () => (mine = await api.myShared()));
	});
	const look = (e?: SubmitEvent) => {
		e?.preventDefault();
		act('codes', async () => (offer = await api.shared({ code: code.trim() })));
	};
	const take = () =>
		act('import', async () => {
			const made = await api.adopt({ code: offer!.entry.code });
			keep(made);
			open = false;
			go({ page: 'instance', id: made.id });
		});
</script>

<div class="small">
	<Dialog bind:open title="Copy an instance with a code">
		<div class="stack">
			<form class="find" onsubmit={look}>
				<Field label="Code">
					{#snippet control(own)}
						<input
							bind:value={code}
							maxlength="8"
							required
							spellcheck="false"
							autocapitalize="characters"
							oninput={() => (offer = undefined)}
							{...own}
						/>
					{/snippet}
				</Field>
				<button disabled={app.busy.codes}>Look it up</button>
			</form>
			{#if offer}
				{const { entry, contents } = $derived(offer)}
				<div class="panel stack">
					<div>
						<h3>{entry.name}</h3>
						<p class="muted">{what(entry)}, {contents.items.length} projects</p>
					</div>
					{#if contents.missing.length}
						<p>
							Not included, as no site has them: {contents.missing.slice(0, 8).join(', ')}{contents.missing
								.length > 8
								? ` and ${contents.missing.length - 8} more`
								: ''}
						</p>
					{/if}
					<p class="muted">Mods run on your computer. Only take a code from somebody you know.</p>
					<div class="answers">
						<button type="button" class="primary" disabled={app.busy.import} onclick={take}>
							{app.busy.import ? 'Installing' : 'Make this instance'}
						</button>
					</div>
				</div>
			{/if}
			{#if mine.length}
				<div>
					<h3>Yours</h3>
					<ul>
						{#each mine as one (one.id)}
							<li>
								<span><strong>{one.name}</strong> <span class="muted">{what(one)}</span></span>
								<button type="button" onclick={() => ((code = one.code), look())}>Choose</button>
							</li>
						{/each}
					</ul>
				</div>
			{/if}
		</div>
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 32rem;
	}
	.find {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: end;
		gap: 0.75rem;
	}
	.panel {
		padding: 1rem;
	}
	h3 {
		font-size: 1.125rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		min-height: 3rem;
	}
</style>
