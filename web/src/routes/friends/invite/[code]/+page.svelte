<script lang="ts">
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<Head title="Friend invitation" />

<div class="panel invite">
	<Avatar name={data.name} src={data.avatar} size="big" />
	<h1>{data.name} wants to be your friend</h1>
	<p class="muted">Friends see when the other plays, if the launcher shows it.</p>
	<Problem problem={form?.problem} />
	<form method="POST" class="answers" {@attach enhance(submit('You are friends now'))}>
		<a class="button" href="/users/{data.username}">See their profile</a>
		<button class="primary">Become friends</button>
	</form>
</div>

<style>
	.invite {
		display: grid;
		justify-items: center;
		gap: 0.9rem;
		max-width: 30rem;
		margin-inline: auto;
		padding: 2rem 1.25rem;
		text-align: center;
		overflow-wrap: anywhere;
	}
</style>
