<script lang="ts">
	import FriendList from '#web/lib/components/FriendList.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Friend, type GameFriend, type Settings } from './api.ts';
	import { together } from './friends.ts';
	import JoinWorld from './JoinWorld.svelte';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';
	let list = $state<Friend[]>();
	let game = $state<GameFriend[]>([]);
	let name = $state('');
	/** The account that asks; empty for the one in use. */
	let via = $state('');
	/** The code of the friend who is being joined. */
	let code = $state('');
	let joining = $state(false);
	let adding = $state(false);
	let microsoft = $derived(app.players?.all.length ?? 0);
	/** Of the world that is open for friends here. */
	let hosting = $state<string | null>(null);
	const look = () =>
		act('friends', async () => ([list, hosting] = [await api.friends(), await api.myWorld()]));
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
	const addFriend = (e: SubmitEvent) => {
		e.preventDefault();
		change(async () => {
			await api.befriend({ name: name.trim(), via });
			toast('Asked');
			name = '';
			adding = false;
		});
	};
	const save = (change: Partial<Settings>) =>
		act('settings', async () => {
			app.settings = { ...app.settings, ...change };
			await api.setSettings({ settings: $state.snapshot(app.settings) });
		});
	let people = $derived(together(list ?? [], game, app.accounts, microsoft));
</script>

<div class="stack page">
	{#if !app.me}
		<h1>Friends</h1>
		<div class="panel stack box">
			<p>Sign in to ModKitsu to add friends, see who plays and join their worlds.</p>
			<div>
				<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
					{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
				</button>
			</div>
		</div>
	{:else}
		<FriendList {people} bind:adding>
			{#snippet actions({ mine: f })}
				{#if f}
					{#if f.code}
						<button type="button" class="primary" onclick={() => ((code = f.code), (joining = true))}>
							Join
						</button>
					{/if}
					{#if hosting && f.state === 'friend' && f.online}
						<button
							type="button"
							onclick={() =>
								change(async () => {
									await api.inviteFriend({ id: f.user_id, via: f.via });
									toast('Invitation sent');
								})}
						>
							Invite to my world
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
						class="quiet danger"
						onclick={() => change(() => api.unfriend({ id: f.user_id, via: f.via }))}
					>
						{f.state === 'asks' ? 'Decline' : f.state === 'asked' ? 'Take back' : 'Remove'}
					</button>
				{/if}
			{/snippet}
			{#snippet add()}
				<form class="stack" onsubmit={addFriend}>
					<Field
						label="Their ModKitsu user name"
						hint="They see your request on the site and in the launcher."
					>
						{#snippet control(own)}
							<input
								bind:value={name}
								required
								maxlength="40"
								spellcheck="false"
								autocomplete="off"
								{...own}
							/>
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
					<div class="answers"><button class="primary" disabled={app.busy.friend}>Send request</button></div>
				</form>
			{/snippet}
		</FriendList>
		<label class="panel box line">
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
		<label class="panel box line">
			<span>
				<strong>Tell me when a friend opens a world</strong>
				<span class="muted">A notification on your desktop, while the launcher runs.</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.notify}
				onchange={(e) => save({ notify: e.currentTarget.checked })}
			/>
		</label>
		{#if game.length}
			<p class="muted">Friends from Minecraft are only listed here. Add or remove them in the game.</p>
		{/if}
	{/if}
</div>

{#if joining}<JoinWorld bind:open={joining} given={code} />{/if}

<style>
	.page {
		max-width: 60rem;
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
	.line > span {
		display: grid;
	}
</style>
