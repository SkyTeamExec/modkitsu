<script lang="ts">
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';
	import { grouped } from '#lib/friends.ts';
	import { poll } from '#lib/poll.ts';

	let { data, form } = $props();
	let groups = $derived(grouped(data.friends));
	$effect(() => poll(30_000));

	const doing = (f: (typeof data.friends)[number]) =>
		f.state === 'asks'
			? 'Wants to be your friend'
			: f.state === 'asked'
				? 'Has not answered yet'
				: !f.online
					? 'Offline'
					: f.playing
						? `Playing ${f.playing}`
						: 'Online';
</script>

<Head title="Friends" />

<div class="stack page">
	<h1>Friends</h1>
	<Problem problem={form?.problem} />
	<form method="POST" action="?/add" class="panel add" {@attach enhance(submit('Asked', { reset: true }))}>
		<Field label="Add a friend by user name">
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
		<button class="primary">Ask</button>
	</form>

	{#each [['Asking you', groups.asks], ['Online', groups.online], ['Others', groups.others]] as const as [title, list] (title)}
		{#if list.length}
			<section class="stack">
				<h2>{title} <span class="muted">{list.length}</span></h2>
				<ul>
					{#each list as f (f.user_id)}
						<li class="panel">
							<span class={['face', { online: f.online }]}>
								<Avatar name={f.name || '?'} src={f.avatar} />
							</span>
							<span class="who">
								{#if f.name}<a class="title" href="/users/{f.name}">{f.name}</a>
								{:else}<strong>Somebody</strong>{/if}
								<span class="muted">{doing(f)}</span>
							</span>
							<span class="answers">
								{#if f.code}
									<Copy text={f.code} what="Code" label="Copy world code" />
								{/if}
								{#if f.state === 'asks'}
									<form method="POST" action="?/accept" {@attach enhance(submit('You are friends now'))}>
										<button class="primary" name="id" value={f.user_id}>Accept</button>
									</form>
								{/if}
								<form method="POST" action="?/remove" {@attach enhance(submit('Removed'))}>
									<button
										class="quiet"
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
							</span>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	{/each}

	{#if !data.friends.length}
		<EmptyState title="No friends yet">
			<p>
				Ask for the user name of somebody you play with, and they see your request here and in the launcher.
			</p>
			<a class="button" href="/launcher">Get the launcher</a>
		</EmptyState>
	{:else}
		<p class="muted">
			Friends are seen as online while their launcher is open and they chose to show it. To join a world, copy
			its code into the launcher.
		</p>
	{/if}
</div>

<style>
	.page {
		width: 100%;
		max-width: 48rem;
		margin-inline: auto;
	}
	.add {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: end;
		gap: 0.75rem;
		padding: 1.25rem;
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
		padding: 0.85rem 1rem;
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
		display: grid;
		flex: 1 1 10rem;
		justify-items: start;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.who .muted {
		font-size: var(--small);
	}
	.answers {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
</style>
