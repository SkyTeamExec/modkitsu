<script lang="ts">
	import { enhance } from '$app/forms';
	import Head from '#lib/components/Head.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProviderMark from '#lib/components/ProviderMark.svelte';
	import { providerName } from '#lib/providers.ts';
	let { data, form } = $props();
	const back = encodeURIComponent('/signin/2fa?next=%2Fsignin%2Flink');
	let name = $derived(providerName(data.provider));
</script>

<Head title="Link your account" />

<div class="page stack">
	{#if data.username}
		<h1>Link {name} to your account?</h1>
		<p>
			You are signed in as <strong>{data.username}</strong>. Once linked, {name} ({data.email}) signs you in
			to this account too.
		</p>
		{#if form?.error}<Notice tone="bad"><p>{form.error}</p></Notice>{/if}
		<form method="post" {@attach enhance()}>
			<button class="primary">Link {name}</button>
		</form>
	{:else}
		<h1>You may have an account already</h1>
		<p>
			An account here has the same confirmed address as your {name}, <strong>{data.email}</strong>. To link
			the two, first sign in the way you did before.
		</p>
		<ul>
			{#each data.with as id (id)}
				<li>
					<a class="button" href="/v1/auth/{id}/start?redirect={back}" data-sveltekit-reload>
						<ProviderMark of={id} />Sign in with {providerName(id)} and link
					</a>
				</li>
			{/each}
		</ul>
		<hr />
		<p class="muted">
			Not yours, or do you want to keep them apart? A new account starts empty, and two accounts cannot be
			merged later.
		</p>
	{/if}
	<!-- Identity itself answers, as it sets the session. -->
	<form method="post" action="/v1/auth/pending" data-sveltekit-reload>
		<button>Make a new account with {name}</button>
	</form>
</div>

<style>
	.page {
		max-width: 34rem;
		margin: clamp(0rem, 8vh, 5rem) auto 0;
		padding: clamp(1.5rem, 5vw, 3rem);
		border: 1px solid var(--line);
		border-radius: 1.5rem;
		background: var(--panel);
		box-shadow: var(--shadow);
	}
	strong {
		overflow-wrap: anywhere;
	}
	ul {
		display: grid;
		gap: 0.6rem;
		padding: 0;
		list-style: none;
	}
	hr {
		border: 0;
		border-top: 1px solid var(--line);
	}
	:is(.button, button) {
		gap: 0.9rem;
		width: 100%;
		min-height: 3.1rem;
	}
</style>
