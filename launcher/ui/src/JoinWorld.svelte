<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { api } from './api.ts';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';
	import { what } from './words.ts';
	let { open = $bindable(), given = '' }: { open: boolean; given?: string } = $props();
	// svelte-ignore state_referenced_locally
	let code = $state(given);
	let id = $state(app.instances?.[0]?.id ?? '');
	const join = (e: SubmitEvent) => {
		e.preventDefault();
		act(`play ${id}`, async () => {
			// A world opened to a network asks Microsoft who comes, so no other account gets in.
			await api.worldJoin({ id, code: code.trim(), mode: 'microsoft' });
			open = false;
		});
	};
</script>

<div class="small">
	<Dialog bind:open title="Join a friend">
		{#if !app.me}
			<div class="stack">
				<p>Sign in to ModKitsu to join a friend’s world.</p>
				<div class="answers">
					<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
						{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
					</button>
				</div>
			</div>
		{:else if !app.instances?.length}
			<p>Make an instance first, with the version of the game that your friend plays.</p>
		{:else}
			<form class="stack" onsubmit={join}>
				<Field label="Code from your friend">
					{#snippet control(own)}
						<input
							bind:value={code}
							maxlength="8"
							required
							spellcheck="false"
							autocapitalize="characters"
							{...own}
						/>
					{/snippet}
				</Field>
				<Field label="Play it with" hint="The same version and mods as your friend">
					{#snippet control(own)}
						<select bind:value={id} {...own}>
							{#each app.instances ?? [] as one (one.id)}
								<option value={one.id}>{one.name} — {what(one)}</option>
							{/each}
						</select>
					{/snippet}
				</Field>
				<p class="muted">A friend’s world takes Microsoft accounts only.</p>
				<div class="answers">
					<button class="primary" disabled={app.busy[`play ${id}`] || id in app.games}>
						{app.busy[`play ${id}`] ? 'Starting' : 'Join'}
					</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 28rem;
	}
</style>
