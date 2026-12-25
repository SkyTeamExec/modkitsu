<script lang="ts">
	let { data } = $props();
	const providers = [
		['github', 'GitHub'],
		['discord', 'Discord']
	];
</script>

<svelte:head><title>Sign in | ModKitsu</title></svelte:head>

<div class="stack">
	<h1>Sign in</h1>
	<p>You need an account to publish or to report a project. Searching and downloading work without one.</p>
	<ul>
		{#each providers as [id, name] (id)}
			<li>
				<a class="button" href="/v1/auth/{id}/start?redirect={data.returnTo}" data-sveltekit-reload>
					Continue with {name}
				</a>
			</li>
		{/each}
	</ul>
	<p class="muted">
		We receive your user name, display name and picture from the one you choose, never your password or email
		address. The first sign-in creates your account. See the <a href="/legal/terms">terms</a> and
		<a href="/legal/privacy">privacy</a> drafts.
	</p>
</div>

<style>
	.stack {
		max-width: 26rem;
	}
	ul {
		display: grid;
		gap: 0.6rem;
		padding: 0;
		list-style: none;
	}
	.button {
		width: 100%;
	}
</style>
