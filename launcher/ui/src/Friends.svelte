<script lang="ts">
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Friend, type GameFriend, type Settings } from './api.ts';
	import JoinWorld from './JoinWorld.svelte';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';
	import { together } from './friends.ts';
	let list = $state<Friend[]>();
	let game = $state<GameFriend[]>([]);
	let name = $state('');
	/** The account that asks; empty for the one in use. */
	let via = $state('');
	/** The code of the friend who is being joined. */
	let code = $state('');
	let joining = $state(false);
	let microsoft = $derived(app.players?.all.length ?? 0);
	const look = () => act('friends', async () => (list = await api.friends()));
	/** Of the game. Without them the page still stands, so their failure is said on its own. */
	const lookInGame = () => act('game friends', async () => (game = await api.gameFriends()));
	$effect(() => {
		void app.me?.id;
		if (!app.me) return;
		look();
		const timer = setInterval(() => document.hidden || look(), 30_000);
		return () => clearInterval(timer);
	});
	// Mojang limits how often it is asked, so these are read when the page opens.
	$effect(() => {
		if (microsoft) lookInGame();
		else game = [];
	});
	const change = (what: () => Promise<void>) =>
		act('friend', async () => {
			await what();
			await look();
		});
	const add = (e: SubmitEvent) => {
		e.preventDefault();
		change(async () => {
			await api.befriend({ name: name.trim(), via });
			toast('Asked');
			name = '';
		});
	};
	const save = (change: Partial<Settings>) =>
		act('settings', async () => {
			app.settings = { ...app.settings, ...change };
			await api.setSettings({ settings: $state.snapshot(app.settings) });
		});
	let groups = $derived(together(list ?? [], game, app.accounts, microsoft));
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
		<div class="panel box stack">
			<form class={['add', { several: app.accounts.length > 1 }]} onsubmit={add}>
				<Field label="Add a friend by ModKitsu user name">
					{#snippet control(own)}
						<input bind:value={name} required maxlength="40" spellcheck="false" autocomplete="off" {...own} />
					{/snippet}
				</Field>
				{#if app.accounts.length > 1}
					<Field label="Ask as">
						{#snippet control(own)}
							<select bind:value={via} {...own}>
								{#each app.accounts as a (a.id)}
									<option value={a.active ? '' : a.id}>{a.username}</option>
								{/each}
							</select>
						{/snippet}
					</Field>
				{/if}
				<button class="primary" disabled={app.busy.friend}>Ask</button>
			</form>
			<label class="line">
				<span>
					<strong>Show my friends when I play</strong>
					<span class="muted">
						That you are online, the instance you play and the code of a world you opened.
						{#if app.accounts.length > 1}Only as {app.me.username}, the account in use.{/if}
					</span>
				</span>
				<input
					type="checkbox"
					role="switch"
					checked={app.settings.appear}
					onchange={(e) => save({ appear: e.currentTarget.checked })}
				/>
			</label>
		</div>
	{/if}

	{#each groups as [title, people] (title)}
		<section class="stack">
			<h2>{title} <span class="muted">{people.length}</span></h2>
			<ul>
				{#each people as p (p.key)}
					<li class="panel">
						<span class={['face', { online: p.online }]}><Avatar name={p.name || '?'} src="" /></span>
						<span class="who">
							<strong>{p.name || 'Somebody'}</strong>
							<span class="muted">{p.about}</span>
						</span>
						{#if p.mine}{@render answers(p.mine)}{/if}
					</li>
				{/each}
			</ul>
		</section>
	{:else}
		{#if list}
			<p class="muted">Nobody yet. Ask for the ModKitsu user name of a friend.</p>
		{/if}
	{/each}
	{#if game.length}
		<p class="muted">Friends from Minecraft are only listed here. Add or remove them in the game.</p>
	{/if}
</div>

{#snippet answers(f: Friend)}
	<span class="answers">
		{#if f.code}
			<button type="button" class="primary" onclick={() => ((code = f.code), (joining = true))}>
				Join
			</button>
		{/if}
		{#if f.state === 'asks'}
			<button
				type="button"
				class="primary"
				onclick={() => change(() => api.befriend({ name: f.user_id, via: f.via }))}
			>
				Accept
			</button>
		{/if}
		<button
			type="button"
			class="quiet"
			onclick={() => change(() => api.unfriend({ id: f.user_id, via: f.via }))}
		>
			{f.state === 'asks' ? 'Decline' : f.state === 'asked' ? 'Take back' : 'Remove'}
		</button>
	</span>
{/snippet}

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
	.add.several {
		grid-template-columns: minmax(0, 1fr) minmax(0, 12rem) auto;
	}
	h2 {
		font-size: 1.125rem;
	}
	ul {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1rem;
		padding: 0.75rem 1rem;
	}
	.face {
		position: relative;
		display: flex;
	}
	.face.online::after {
		content: '';
		position: absolute;
		right: -2px;
		bottom: -2px;
		width: 0.8rem;
		height: 0.8rem;
		border: 2px solid var(--panel);
		border-radius: 50%;
		background: var(--ok);
	}
	.who {
		flex: 1 1 10rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.who .muted {
		font-size: var(--small);
	}
</style>
