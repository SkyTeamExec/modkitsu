<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Fox from '#lib/components/Fox.svelte';
	import Land from '#lib/components/Land.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProviderMark from '#lib/components/ProviderMark.svelte';
	import { providerName } from '#lib/providers.ts';

	let { data } = $props();
	const problems: Record<string, string> = {
		cancelled: 'You cancelled signing in. Nothing was changed; choose a provider to try again.',
		expired: 'That sign-in took too long or was started in another window. Start again here.',
		failed: 'The provider did not confirm who you are. Try again, or choose another one.'
	};
	let problem = $derived(problems[data.problem ?? '']);
</script>

<Head title="Sign in" />

<div class="page">
	<div class="stack">
		<h1>Sign in</h1>
		<p>You need an account to publish, follow or comment. Searching and downloading work without one.</p>
		{#if problem}<Notice><p>{problem}</p></Notice>{/if}
		{#if data.providers.length}
			<ul>
				{#each data.providers as id (id)}
					<li>
						<a class="button" href="/v1/auth/{id}/start?redirect={data.returnTo}" data-sveltekit-reload>
							<ProviderMark of={id} />Continue with {providerName(id)}
						</a>
					</li>
				{/each}
			</ul>
		{:else}
			<Notice><p>Signing in does not work right now. Try again in a few minutes.</p></Notice>
		{/if}
		<p class="muted">
			The first sign-in creates your account. We never receive your password. Your email address is for
			notifications and for finding your own account again; nobody else sees it. See the <a
				href="/legal/terms"
			>
				terms
			</a>
			and
			<a href="/legal/privacy">privacy</a> drafts.
		</p>
	</div>
	<div class="fox-side" aria-hidden="true">
		{#if data.season !== 'none'}<div class="land"><Land season={data.season} /></div>{/if}
		<Fox pose="hello" />
	</div>
</div>

<style>
	.page {
		display: grid;
		max-width: 56rem;
		margin: clamp(0rem, 8vh, 5rem) auto 0;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.5rem;
		background: var(--panel);
		box-shadow: var(--shadow);
	}
	.stack {
		align-content: center;
		padding: clamp(1.5rem, 5vw, 3rem);
	}
	ul {
		display: grid;
		gap: 0.6rem;
		padding: 0;
		list-style: none;
	}
	.button {
		justify-content: start;
		gap: 0.9rem;
		width: 100%;
		min-height: 3.1rem;
		padding-inline: 1.1rem;
	}
	.fox-side {
		display: none;
	}
	@media (min-width: 60rem) {
		.page {
			grid-template-columns: 1fr 1fr;
		}
		.land {
			position: absolute;
			inset: auto 0 0;
			height: 75%;
		}
		.fox-side {
			position: relative;
			isolation: isolate;
			display: grid;
			align-items: end;
			justify-items: center;
			padding: 2rem 2rem 0;
			background: linear-gradient(var(--air) 60%, var(--hill-2) 60%);
		}
		.fox-side > :global(svg) {
			z-index: 1;
			width: 22rem;
		}
	}
</style>
