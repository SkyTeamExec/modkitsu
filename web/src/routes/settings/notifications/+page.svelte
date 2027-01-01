<script lang="ts">
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';
	import { NOTICES } from '#lib/notices.ts';

	let { data, form } = $props();
	const ways = [
		['inbox', 'Inbox'],
		['email', 'Email']
	] as const;
</script>

<Head title="Notification settings" />

<form
	method="POST"
	action="?/preferences"
	class="panel setting"
	{@attach enhance(submit('Preferences saved'))}
>
	<div class="about">
		<h2>What you hear about</h2>
		<p>
			The <a href="/notifications">inbox</a> is on this site.
			{#if data.email}
				Email goes to <strong>{data.email}</strong>, which you confirmed at a site you sign in with.
			{:else}
				There is no email address for you yet. Sign out and in again, or
				<a href="/settings/accounts">link an account</a> that has a confirmed one.
			{/if}
		</p>
	</div>
	<div class="stack">
		<ul>
			{#each data.preferences as p (p.id)}
				{let { label, icon } = $derived(NOTICES[p.kind])}
				<li>
					<Icon name={icon} />
					<p>{label}</p>
					{#each ways as [way, name] (way)}
						<label>
							<input
								type="checkbox"
								role="switch"
								name="{way}-{p.kind}"
								checked={p[way]}
								aria-label="{name}: {label}"
							/>
							<span aria-hidden="true">{name}</span>
						</label>
					{/each}
				</li>
			{/each}
		</ul>
		<Problem problem={form?.problem} />
		<div><button class="primary">Save preferences</button></div>
	</div>
</form>

{#if data.webhook !== undefined}
	<form method="POST" action="?/webhook" class="panel setting" {@attach enhance(submit('Webhook saved'))}>
		<div class="about">
			<h2>Webhook</h2>
			<p>
				A crash of a server or a silent node is also sent to this address: the webhook of a Discord or Slack
				channel.
			</p>
		</div>
		<div class="stack">
			<Field label="Address" hint="Saving sends a test message. Empty it and save to stop.">
				{#snippet control(own)}
					<input
						type="url"
						name="url"
						value={data.webhook}
						placeholder="https://discord.com/api/webhooks/…"
						maxlength="500"
						autocomplete="off"
						{...own}
					/>
				{/snippet}
			</Field>
			<div><button class="primary">Save webhook</button></div>
		</div>
	</form>
{/if}

<style>
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-columns: auto auto 1fr;
		align-items: center;
		gap: 0.6rem 1rem;
		padding: 1rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li:first-child {
		padding-top: 0;
	}
	li p {
		grid-column: 2 / -1;
	}
	li > :global(svg) {
		color: var(--ink-2);
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	label:first-of-type {
		grid-column: 2;
	}
	@container (min-width: 36rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) auto auto;
			gap: 0.6rem 1.25rem;
		}
		li p,
		label:first-of-type {
			grid-column: auto;
		}
	}
</style>
