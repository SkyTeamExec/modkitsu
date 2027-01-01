<script lang="ts">
	import Field from '#web/lib/components/Field.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Friend, type Settings } from './api.ts';
	import JoinWorld from './JoinWorld.svelte';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';
	let list = $state<Friend[]>();
	let name = $state('');
	/** The code of the friend who is being joined. */
	let code = $state('');
	let joining = $state(false);
	const look = () => act('friends', async () => (list = await api.friends()));
	$effect(() => {
		if (!app.me) return;
		look();
		const timer = setInterval(() => document.hidden || look(), 30_000);
		return () => clearInterval(timer);
	});
	const change = (what: () => Promise<void>) =>
		act('friend', async () => {
			await what();
			await look();
		});
	const add = (e: SubmitEvent) => {
		e.preventDefault();
		change(async () => {
			await api.befriend({ name: name.trim() });
			toast('Asked');
			name = '';
		});
	};
	const save = (change: Partial<Settings>) =>
		act('settings', async () => {
			app.settings = { ...app.settings, ...change };
			await api.setSettings({ settings: $state.snapshot(app.settings) });
		});
	let asks = $derived(list?.filter((f) => f.state === 'asks') ?? []);
	let others = $derived(list?.filter((f) => f.state !== 'asks') ?? []);
	const doing = (f: Friend) =>
		f.state === 'asked'
			? 'Has not answered yet'
			: !f.online
				? 'Offline'
				: f.playing
					? `Playing ${f.playing}`
					: 'Online';
</script>

<div class="stack page">
	<h1>Friends</h1>
	{#if !app.me}
		<div class="panel stack box">
			<p>Sign in to ModKitsu to add friends, see who plays and join their worlds.</p>
			<div>
				<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
					{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
				</button>
			</div>
		</div>
	{:else}
		<label class="panel box line">
			<span>
				<strong>Show my friends when I play</strong>
				<span class="muted">
					That you are online, the instance you play and the code of a world you opened.
				</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.appear}
				onchange={(e) => save({ appear: e.currentTarget.checked })}
			/>
		</label>
		<form class="add" onsubmit={add}>
			<Field label="Add a friend by user name">
				{#snippet control(own)}
					<input bind:value={name} required maxlength="40" spellcheck="false" autocomplete="off" {...own} />
				{/snippet}
			</Field>
			<button class="primary" disabled={app.busy.friend}>Ask</button>
		</form>

		{#if asks.length}
			<section class="stack">
				<h2>Asking you</h2>
				<ul class="panel">
					{#each asks as f (f.user_id)}
						<li>
							<strong>{f.name || 'Somebody'}</strong>
							<span class="answers">
								<button type="button" onclick={() => change(() => api.unfriend({ id: f.user_id }))}>
									Decline
								</button>
								<button
									type="button"
									class="primary"
									onclick={() => change(() => api.befriend({ name: f.user_id }))}
								>
									Accept
								</button>
							</span>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if others.length}
			<ul class="panel">
				{#each others as f (f.user_id)}
					<li>
						<span class="who">
							<strong>{f.name || 'Somebody'}</strong>
							<span class="muted">{doing(f)}</span>
						</span>
						<span class="answers">
							{#if f.code}
								<button type="button" class="primary" onclick={() => ((code = f.code), (joining = true))}>
									Join
								</button>
							{/if}
							<button
								type="button"
								class="quiet"
								onclick={() => change(() => api.unfriend({ id: f.user_id }))}
							>
								{f.state === 'asked' ? 'Take back' : 'Remove'}
							</button>
						</span>
					</li>
				{/each}
			</ul>
		{:else if list && !asks.length}
			<p class="muted">Nobody yet. Ask for the ModKitsu user name of a friend.</p>
		{/if}
	{/if}
</div>

{#if joining}<JoinWorld bind:open={joining} given={code} />{/if}

<style>
	.page {
		max-width: 44rem;
		margin-inline: auto;
	}
	.box {
		padding: 1rem 1.25rem;
	}
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
	}
	.line > span,
	.who {
		display: grid;
	}
	.add {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: end;
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	ul {
		padding: 0.25rem 1.25rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		min-height: 4rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
</style>
