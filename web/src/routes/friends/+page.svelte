<script lang="ts">
	import { enhance } from '$app/forms';
	import type { SubmitFunction } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import FriendList from '#lib/components/FriendList.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Suggest from '#lib/components/Suggest.svelte';
	import { inLauncher } from '#lib/fleet.ts';
	import { submit } from '#lib/form.ts';
	import { seen, type Person } from '#lib/friends.ts';
	import { poll } from '#lib/poll.ts';
	import { menu } from '#lib/popup.ts';

	let { data, form } = $props();
	type Friend = (typeof data.friends)[number];
	let adding = $state(false);
	let settings = $state(false);
	let naming = $state<Friend>();
	let inviting = $state<Friend>();
	/** The code of a world that no launcher took. */
	let unanswered = $state('');
	// Who goes silent tells nobody, so the list is asked for again besides what realtime brings.
	$effect(() => poll(30_000));

	const about = (f: Friend) =>
		f.state === 'asks'
			? 'Wants to be your friend'
			: f.state === 'asked'
				? 'Has not answered yet'
				: !f.online
					? seen(f.last_seen)
					: f.playing
						? `Playing ${f.playing}`
						: 'Online';
	let people = $derived<(Person & { friend: Friend })[]>(
		data.friends.map((f) => ({
			key: f.user_id,
			name: f.nickname || f.name,
			avatar: f.avatar,
			href: f.name ? `/users/${f.name}` : undefined,
			about: f.nickname ? `${f.name} · ${about(f)}` : about(f),
			online: f.online,
			state: f.state,
			friend: f
		}))
	);

	/** The dialog goes once the answer is in, and stays to say why it did not work. */
	const closing =
		(done: string, close: () => void): SubmitFunction =>
		(input) => {
			const first = submit(done, { reset: true })(input) as Exclude<
				ReturnType<SubmitFunction>,
				Promise<unknown>
			>;
			return async (answer) => {
				if (first) await first(answer);
				if (answer.result.type === 'success') close();
			};
		};
	async function find(q: string, signal: AbortSignal) {
		if (q.length < 2) return [];
		const answer = await fetch(`/v1/me/user-suggestions?q=${encodeURIComponent(q)}`, { signal }).catch(
			() => null
		);
		if (!answer?.ok) return [];
		const { items } = (await answer.json()) as { items: { username: string }[] };
		return items.map((u) => ({ value: u.username, label: u.username }));
	}
	const join = (code: string) => inLauncher(code, () => (unanswered = code), 'world');
</script>

<Head title="Friends" />

<div class="stack page">
	{#if form && !('name' in form)}<Problem problem={form.problem} />{/if}
	{#if data.world}
		<section class="panel invited">
			<p>A friend invites you into their world.</p>
			<button type="button" class="primary needs-js" onclick={() => join(data.world)}>Join</button>
			<Copy text={data.world} what="Code" label="Copy code" />
			<a href="/launcher">Get the launcher</a>
		</section>
	{/if}
	<FriendList {people} bind:adding>
		{#snippet more()}
			<button type="button" class="needs-js" onclick={() => (settings = true)}>
				<Icon name="settings" />Privacy and link
			</button>
		{/snippet}
		{#snippet actions({ friend: f })}
			{let id = $derived(`friend-${f.user_id}`)}
			{#if f.code}
				<button type="button" class="primary needs-js" onclick={() => join(f.code)}>Join</button>
				<Copy text={f.code} what="Code" label="Copy code" />
			{/if}
			{#if f.state === 'asks'}
				<form method="POST" action="?/accept" {@attach enhance(submit('You are friends now'))}>
					<button class="primary" name="id" value={f.user_id}>Accept</button>
				</form>
			{/if}
			{#if f.state !== 'friend'}
				<form method="POST" action="?/remove" {@attach enhance(submit('Removed'))}>
					<button class="quiet danger" name="id" value={f.user_id}>
						{f.state === 'asks' ? 'Decline' : 'Take back'}
					</button>
				</form>
			{/if}
			<button type="button" class="quiet needs-js" popovertarget={id}>
				<Icon name="more" /><span class="visually-hidden">More about {f.nickname || f.name}</span>
			</button>
			<div {id} popover="auto" class="pop menu" ontoggle={menu}>
				{#if f.state === 'friend'}
					<button type="button" popovertarget={id} popovertargetaction="hide" onclick={() => (naming = f)}>
						<Icon name="edit" />Nickname
					</button>
					{#if data.servers.length}
						<button
							type="button"
							popovertarget={id}
							popovertargetaction="hide"
							onclick={() => (inviting = f)}
						>
							<Icon name="server" />Invite to a server
						</button>
					{/if}
					<form method="POST" action="?/remove" {@attach enhance(submit('Removed'))}>
						<button
							class="danger"
							name="id"
							value={f.user_id}
							data-confirm="Remove {f.name || 'this friend'}? You no longer see when the other plays."
							data-action="Remove"
						>
							<Icon name="trash" />Remove
						</button>
					</form>
				{/if}
				<form method="POST" action="?/block" {@attach enhance(submit('Blocked'))}>
					<button
						class="danger"
						name="id"
						value={f.user_id}
						data-confirm="Block {f.name ||
							'this person'}? You stop being friends, and their requests no longer reach you."
						data-action="Block"
					>
						<Icon name="ban" />Block
					</button>
				</form>
			</div>
		{/snippet}
		{#snippet add()}
			<form
				method="POST"
				action="?/add"
				class="stack"
				{@attach enhance(closing('Asked', () => (adding = false)))}
			>
				{#if form && 'name' in form}<Problem problem={form.problem} />{/if}
				<Field label="Their ModKitsu user name" hint="They see your request here and in the launcher.">
					{#snippet control(own)}
						<Suggest
							label="User names"
							{find}
							name="name"
							value={form?.name ?? ''}
							required
							maxlength={40}
							spellcheck="false"
							{...own}
						/>
					{/snippet}
				</Field>
				<div class="answers"><button class="primary">Send request</button></div>
			</form>
		{/snippet}
	</FriendList>
	<p class="muted">
		Friends are seen as online while their launcher is open and they chose to show it. <a href="/launcher">
			Get the launcher
		</a>
	</p>
</div>

<div class="small">
	<Dialog bind:open={() => !!naming, (open) => open || (naming = undefined)} title="Nickname">
		{#if naming}
			<form
				method="POST"
				action="?/nickname"
				class="stack"
				{@attach enhance(closing('Saved', () => (naming = undefined)))}
			>
				<input type="hidden" name="id" value={naming.user_id} />
				<Field label="What you call {naming.name}" hint="Only you see it. Empty takes it away.">
					{#snippet control(own)}
						<input name="nickname" value={naming?.nickname} maxlength="40" autocomplete="off" {...own} />
					{/snippet}
				</Field>
				<div class="answers"><button class="primary">Save</button></div>
			</form>
		{/if}
	</Dialog>
	<Dialog bind:open={() => !!inviting, (open) => open || (inviting = undefined)} title="Invite to a server">
		{#if inviting}
			<form
				method="POST"
				action="?/invite"
				class="stack"
				{@attach enhance(closing('Invitation sent', () => (inviting = undefined)))}
			>
				<input type="hidden" name="id" value={inviting.user_id} />
				<Field label="Server" hint="{inviting.name} gets the link to its page in their inbox.">
					{#snippet control(own)}
						<select name="code" {...own}>
							{#each data.servers as s (s.code)}<option value={s.code}>{s.name}</option>{/each}
						</select>
					{/snippet}
				</Field>
				<div class="answers"><button class="primary">Send invitation</button></div>
			</form>
		{/if}
	</Dialog>
	<Dialog bind:open={() => !!unanswered, (open) => open || (unanswered = '')} title="No launcher answered">
		<div class="stack">
			<p>Install the ModKitsu launcher or update it, then choose Join again. Or type this code into it.</p>
			<code>{unanswered}</code>
			<div class="answers">
				<Copy text={unanswered} what="Code" label="Copy code" />
				<a class="button primary" href="/launcher"><Icon name="download" />Get the launcher</a>
			</div>
		</div>
	</Dialog>
	<Dialog bind:open={settings} title="Privacy and link">
		<div class="stack">
			<form method="POST" action="?/privacy" class="stack" {@attach enhance(submit('Saved'))}>
				<Field label="Who can ask to be your friend">
					{#snippet control(own)}
						<select name="requests" value={data.requests} {...own}>
							<option value="everyone">Everyone</option>
							<option value="friends_of_friends">Friends of friends</option>
							<option value="nobody">Nobody</option>
						</select>
					{/snippet}
				</Field>
				<div class="answers"><button class="primary">Save</button></div>
			</form>
			<div class="stack">
				<h3>Your invitation link</h3>
				<p class="muted">Who opens it can become your friend at once, whatever is chosen above.</p>
				<code>{data.link}</code>
				<div class="answers">
					<form method="POST" action="?/newlink" {@attach enhance(submit('The link before is gone'))}>
						<button class="danger">New link</button>
					</form>
					<Copy text={data.link} what="Link" label="Copy link" />
				</div>
			</div>
			<div class="stack">
				<h3>Blocked</h3>
				{#if !data.blocked.length}<p class="muted">You blocked nobody.</p>{/if}
				{#each data.blocked as b (b.user_id)}
					<form method="POST" action="?/unblock" class="blocked" {@attach enhance(submit('Unblocked'))}>
						<Avatar name={b.name || '?'} src={b.avatar} />
						<span>{b.name || 'Somebody'}</span>
						<button name="id" value={b.user_id}>Unblock</button>
					</form>
				{/each}
			</div>
		</div>
	</Dialog>
</div>

<style>
	.page {
		width: 100%;
		max-width: 60rem;
		margin-inline: auto;
	}
	.invited {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		padding: 1rem;
		border-color: var(--accent);
	}
	.invited p {
		flex: 1;
		min-width: 14rem;
	}
	.small {
		display: contents;
		--dialog: 28rem;
	}
	h3 {
		font-size: 1rem;
	}
	code {
		overflow-wrap: anywhere;
	}
	.blocked {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.blocked span {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
</style>
