<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let go = $derived(form && 'go' in form ? form.go : undefined);
	$effect(() => {
		if (go) location.href = go;
	});
</script>

<Head title="Sign in the launcher" />

<div class="panel stack">
	{#if go}
		<h1>Go back to the launcher</h1>
		<p role="status">You can close this page. If the launcher still waits, press the button.</p>
		<a class="button primary" href={go}>Continue to the launcher</a>
	{:else}
		<h1>Sign in to the launcher?</h1>
		<div class="who">
			<Avatar name={data.person.name} src={data.person.avatar_url} />
			<p><strong>{data.person.name}</strong><br /><span class="muted">{data.person.username}</span></p>
		</div>
		{#if data.site}
			<p>
				The ModKitsu Launcher on this computer will be signed in to your account, like a browser: you can do
				everything there that you can do on this site.
			</p>
		{:else}
			<p>
				The ModKitsu Launcher on this computer will see your profile and can add, wear and delete your skins.
				It cannot change your account or your projects.
			</p>
		{/if}
		<p class="muted">Only allow this if you just pressed “Sign in to ModKitsu” in the launcher yourself.</p>
		<Problem problem={form && 'problem' in form ? form.problem : undefined} />
		<form method="POST" class="answers" {@attach enhance(submit())}>
			<a class="button" href={data.cancel}>Cancel</a>
			<button class="primary">Sign in</button>
		</form>
		<form
			method="POST"
			action="/signin?/signout&next={encodeURIComponent(page.url.pathname + page.url.search)}"
		>
			<button class="quiet">Use another account</button>
		</form>
		<p class="muted">
			You can end it at any time in Settings, under {data.site ? 'Security' : 'API tokens'}.
		</p>
	{/if}
</div>

<style>
	.panel {
		max-width: 32rem;
		margin-inline: auto;
	}
	.who {
		--face: 3.5rem;
		display: flex;
		align-items: center;
		gap: 1rem;
		overflow-wrap: anywhere;
	}
</style>
