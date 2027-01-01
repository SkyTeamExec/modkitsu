<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProviderMark from '#lib/components/ProviderMark.svelte';
	import { submit } from '#lib/form.ts';
	import { providerName } from '#lib/providers.ts';

	let { data, form } = $props();
	// One that is no longer offered here can still be taken off.
	let providers = $derived([...new Set([...data.offered, ...data.linked])]);
	let ways = $derived(data.linked.filter((id) => data.offered.includes(id)));
	let about = $derived(providerName(data.about ?? ''));
	let problems: Record<string, string> = $derived({
		cancelled: `You cancelled at ${about}. Nothing was linked.`,
		expired: 'That took too long, or you signed in as somebody else meanwhile. Start again here.',
		failed: `${about} did not confirm who you are. Try again.`,
		taken: `That ${about} account already belongs to another ModKitsu account. Sign in with it and unlink it there first.`,
		second: `Another ${about} account is linked already. Unlink it first.`
	});
	let problem = $derived(problems[data.problem ?? '']);
	let go = $derived(form && 'go' in form ? form.go : undefined);
	$effect(() => {
		if (go) location.assign(go);
	});
</script>

<Head title="Linked accounts" />

<section class="panel setting">
	<div class="about">
		<h2>Linked accounts</h2>
		<p>
			Sign in with any of these and you arrive at the same ModKitsu account. You can link one account of each
			site.
		</p>
		<p class="small">
			We keep the number of your account at each site and its confirmed email address, for
			<a href="/settings/notifications">notifications</a>. Linking one does not change your name or picture
			here.
		</p>
	</div>
	<div class="stack">
		<div role="status">
			{#if go}
				<!-- Seen only where no script runs. -->
				<Notice>
					<p><a href={go}>Go on to {providerName(form && 'provider' in form ? form.provider! : '')}</a></p>
				</Notice>
			{:else if problem}<Notice><p>{problem}</p></Notice>
			{:else if data.done && ways.some((id) => id === data.done)}
				<p class="done"><Icon name="check" />{providerName(data.done)} is linked.</p>
			{/if}
		</div>
		<Problem problem={form && 'problem' in form ? form.problem : undefined} />
		<ul>
			{#each providers as id (id)}
				{let linked = $derived(data.linked.includes(id))}
				{let last = $derived(linked && ways.length === 1 && ways[0] === id)}
				<li class={{ linked }}>
					<ProviderMark of={id} />
					<div>
						<h3>{providerName(id)}</h3>
						{#if last}<p class="muted">
								Your only way to sign in. Link another one to be able to unlink it.
							</p>{/if}
					</div>
					{#if linked}<Badge tone="ok">Linked</Badge>{/if}
					{#if !linked}
						<form method="POST" action="?/link" {@attach enhance(submit())}>
							<button name="provider" value={id}>
								<Icon name="link" />Link<span class="visually-hidden"> {providerName(id)}</span>
							</button>
						</form>
					{:else if !last}
						<form method="POST" action="?/unlink" {@attach enhance(submit(`${providerName(id)} unlinked`))}>
							<button
								class="quiet danger"
								name="provider"
								value={id}
								data-confirm="Unlink {providerName(id)}? You can no longer sign in with it."
								data-action="Unlink"
							>
								Unlink<span class="visually-hidden"> {providerName(id)}</span>
							</button>
						</form>
					{/if}
				</li>
			{/each}
		</ul>
	</div>
</section>

<style>
	[role='status']:not(:has(*)) {
		position: absolute;
	}
	.done {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		color: var(--ok);
		font-weight: 500;
	}
	ul {
		display: grid;
		gap: 0.6rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto auto;
		align-items: center;
		gap: 0.5rem 1rem;
		min-height: 4.25rem;
		padding: 0.6rem 0.75rem 0.6rem 1.1rem;
		border: 1px solid var(--line);
		border-radius: 0.9rem;
	}
	.linked {
		background: var(--ground);
	}
	li > :global(svg) {
		width: 1.75rem;
		height: 1.75rem;
	}
	h3 {
		font-size: 1rem;
		font-weight: 500;
	}
	div p.muted,
	.small {
		font-size: var(--small);
	}
</style>
