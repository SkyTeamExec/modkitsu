<script lang="ts">
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatAgo } from '#web/lib/content.ts';
	import { api } from './api.ts';
	import Create from './Create.svelte';
	import Face from './Face.svelte';
	import PlayButton from './PlayButton.svelte';
	import { act, app, go, keep } from './state.svelte.ts';
	import { what } from './words.ts';

	let creating = $state(false);

	const bring = () =>
		act('import', async () => {
			const made = await api.import();
			if (!made) return;
			keep(made);
			go({ page: 'instance', id: made.id });
		});
	const signIn = () => act('sign in', async () => (app.players = await api.signIn()));
</script>

{#snippet ways()}
	<div class="row">
		<button type="button" class={{ primary: !app.instances?.length }} onclick={() => (creating = true)}>
			<Icon name="plus" />New instance
		</button>
		<button type="button" onclick={() => go({ page: 'discover', kind: 'modpack' })}>Browse modpacks</button>
		<button type="button" disabled={app.busy.import} onclick={bring}>Import a file</button>
	</div>
{/snippet}

<div class="stack">
	{#if app.players && !app.players.all.length}
		<section class="panel row sign">
			<div>
				<h2>Sign in to play</h2>
				<p class="muted">With the Microsoft account that owns Minecraft: Java Edition.</p>
			</div>
			{#if app.players.ready}
				<button type="button" class="primary" disabled={app.busy['sign in']} onclick={signIn}>
					{app.busy['sign in'] ? 'Go on in your browser' : 'Sign in with Microsoft'}
				</button>
			{:else}
				<p class="muted">Not possible yet: this build is not registered with Microsoft.</p>
			{/if}
		</section>
	{/if}
	{#if app.instances?.length}
		<header class="row">
			<h1>Your instances</h1>
			{@render ways()}
		</header>
		<ul>
			{#each app.instances as instance (instance.id)}
				<li>
					<button type="button" class="open" onclick={() => go({ page: 'instance', id: instance.id })}>
						<Face src={instance.icon} />
						<span>
							<strong>{instance.name}</strong>
							<span class="muted">{what(instance)}</span>
						</span>
					</button>
					<div class="line">
						<span class="muted">
							{#if instance.id in app.games}Running
							{:else if instance.played}Played {formatAgo(new Date(instance.played * 1000).toISOString())}
							{:else}Not played yet{/if}
						</span>
						<PlayButton {instance} />
					</div>
				</li>
			{/each}
		</ul>
	{:else if app.instances}
		<h1>Your instances</h1>
		<EmptyState title="No instance yet">
			<p>
				An instance is one Minecraft with its own version, mods and worlds. You can have as many as you like.
			</p>
			{@render ways()}
		</EmptyState>
	{/if}
	{#if app.os === 'windows'}
		<section class="panel row sign">
			<div>
				<h2>Minecraft for Windows</h2>
				<p class="muted">Bedrock Edition. ModKitsu only opens it; mods are for Java Edition.</p>
			</div>
			<button type="button" onclick={() => act('bedrock', () => api.openBedrock())}>Open Bedrock</button>
		</section>
	{/if}
</div>

{#if creating}<Create bind:open={creating} />{/if}

<style>
	header,
	.sign {
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(16.5rem, 1fr));
		gap: 0.9rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		align-content: space-between;
		gap: 0.75rem;
		padding: 0.5rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	.open {
		justify-content: start;
		gap: 0.85rem;
		width: 100%;
		min-width: 0;
		padding: 0.5rem;
		border: 0;
		border-radius: 0.7rem;
		background: none;
		text-align: start;
		white-space: normal;
	}
	.open:hover {
		background: var(--hover);
	}
	.open > span:last-child {
		display: grid;
		min-width: 0;
		font-weight: 400;
		overflow-wrap: anywhere;
	}
	strong {
		font-weight: 600;
		line-height: 1.3;
	}
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		padding: 0 0.5rem 0.4rem;
		font-size: var(--small);
	}
	.line :global(button) {
		min-height: 2.35rem;
		font-size: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
</style>
