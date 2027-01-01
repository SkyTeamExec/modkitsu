<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Avatar from '#lib/components/Avatar.svelte';
	import Collections from '#lib/components/Collections.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { enhance } from '$app/forms';
	import { submit } from '#lib/form.ts';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Worn from '#lib/skin/Worn.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data, form } = $props();
	let { person } = $derived(data);
</script>

<Head
	title={person.name}
	about="Projects of {person.name} on ModKitsu."
	type="profile"
	index={!!data.projects.length}
/>

<div class="stack">
	<header>
		<Avatar name={person.name} src={person.avatar_url} size="big" />
		<div>
			<h1>{person.name}</h1>
			{#if person.display_name}<p>{person.username}</p>{/if}
			<p class="muted">
				Here since <time datetime={person.created_at}>{formatDate(person.created_at)}</time>
			</p>
		</div>
		{#if data.skin}{#key data.skin.url}<Worn {...data.skin} name={person.name} />{/key}{/if}
		{#if data.own}<a class="button" href="/settings"><Icon name="settings" />Edit profile</a>{/if}
		{#if data.friend === 'friend'}
			<a class="button" href="/friends"><Icon name="check" />Friends</a>
		{:else if data.friend === 'asked'}
			<a class="button" href="/friends"><Icon name="history" />Request sent</a>
		{:else if data.friend}
			<form
				method="POST"
				action="?/friend"
				{@attach enhance(submit(data.friend === 'asks' ? 'You are friends now' : 'Asked'))}
			>
				<button class="primary">
					<Icon name="plus" />{data.friend === 'asks' ? 'Accept friend request' : 'Add friend'}
				</button>
			</form>
		{/if}
	</header>
	<Problem problem={form?.problem} />
	<h2>Projects</h2>
	{#if data.projects.length}
		<ProjectList items={data.projects} />
	{:else}
		<EmptyState title={data.own ? 'You have no public projects' : 'No public projects'}>
			{#if data.own}
				<p>What you publish appears here for everybody.</p>
				<a class="button primary" href="/dashboard">Your projects</a>
			{:else}
				<p>When {person.name} publishes something, it appears here.</p>
			{/if}
		</EmptyState>
	{/if}
	<Pages next={data.next} />
	{#if data.collections.length}
		<h2>Collections</h2>
		<Collections items={data.collections} />
	{/if}
</div>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1.25rem 1.75rem;
		overflow-wrap: anywhere;
	}
	header div {
		flex: 1;
		min-width: 12rem;
	}
</style>
