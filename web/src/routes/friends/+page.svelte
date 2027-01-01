<script lang="ts">
	import { enhance } from '$app/forms';
	import type { SubmitFunction } from '$app/forms';
	import Copy from '#lib/components/Copy.svelte';
	import Field from '#lib/components/Field.svelte';
	import FriendList from '#lib/components/FriendList.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { inLauncher } from '#lib/fleet.ts';
	import { submit } from '#lib/form.ts';
	import type { Person } from '#lib/friends.ts';
	import { poll } from '#lib/poll.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data, form } = $props();
	let adding = $state(false);
	$effect(() => poll(30_000));

	type Friend = (typeof data.friends)[number];
	const about = (f: Friend) =>
		f.state === 'asks'
			? 'Wants to be your friend'
			: f.state === 'asked'
				? 'Has not answered yet'
				: !f.online
					? 'Offline'
					: f.playing
						? `Playing ${f.playing}`
						: 'Online';
	let people = $derived<(Person & { friend: Friend })[]>(
		data.friends.map((f) => ({
			key: f.user_id,
			name: f.name,
			avatar: f.avatar,
			href: f.name ? `/users/${f.name}` : undefined,
			about: about(f),
			online: f.online,
			state: f.state,
			friend: f
		}))
	);

	/** The dialog goes once the request is out, and stays to say why it is not. */
	const ask: SubmitFunction = (input) => {
		const done = submit('Asked', { reset: true })(input) as Exclude<
			ReturnType<SubmitFunction>,
			Promise<unknown>
		>;
		return async (answer) => {
			if (done) await done(answer);
			if (answer.result.type === 'success') adding = false;
		};
	};
	const join = (code: string) =>
		inLauncher(code, () => toast('No launcher answered. Update or install it, or copy the code.'), 'world');
</script>

<Head title="Friends" />

<div class="stack page">
	{#if form && !('name' in form)}<Problem problem={form.problem} />{/if}
	<FriendList {people} bind:adding>
		{#snippet actions({ friend: f })}
			{#if f.code}
				<button type="button" class="primary needs-js" onclick={() => join(f.code)}>Join</button>
				<Copy text={f.code} what="Code" label="Copy code" />
			{/if}
			{#if f.state === 'asks'}
				<form method="POST" action="?/accept" {@attach enhance(submit('You are friends now'))}>
					<button class="primary" name="id" value={f.user_id}>Accept</button>
				</form>
			{/if}
			<form method="POST" action="?/remove" {@attach enhance(submit('Removed'))}>
				<button
					class="quiet danger"
					name="id"
					value={f.user_id}
					data-confirm={f.state === 'friend'
						? `Remove ${f.name || 'this friend'}? You no longer see when the other plays.`
						: undefined}
					data-action={f.state === 'friend' ? 'Remove' : undefined}
				>
					{f.state === 'asks' ? 'Decline' : f.state === 'asked' ? 'Take back' : 'Remove'}
				</button>
			</form>
		{/snippet}
		{#snippet add()}
			<form method="POST" action="?/add" class="stack" {@attach enhance(ask)}>
				{#if form && 'name' in form}<Problem problem={form.problem} />{/if}
				<Field label="Their ModKitsu user name" hint="They see your request here and in the launcher.">
					{#snippet control(own)}
						<input
							name="name"
							value={form?.name ?? ''}
							required
							maxlength="40"
							spellcheck="false"
							autocomplete="off"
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

<style>
	.page {
		width: 100%;
		max-width: 60rem;
		margin-inline: auto;
	}
</style>
