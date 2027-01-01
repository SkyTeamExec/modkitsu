<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let ending = $derived(form && 'ending' in form ? form.ending : undefined);
	let staff = $derived(['moderator', 'admin'].includes(data.account.role));
	let setup = $derived(form && 'setup' in form ? form.setup : undefined);
	const nameOf = (session: { device: string }) => session.device || 'Unknown device';
</script>

<Head title="Security settings" />

{#snippet code()}
	<Field label="Six-digit code" error={at(problem, 'invalid_code')}>
		{#snippet control(attrs)}
			<input
				class="code"
				name="code"
				inputmode="numeric"
				autocomplete="one-time-code"
				maxlength="7"
				required
				{...attrs}
			/>
		{/snippet}
	</Field>
	<Problem {problem} fields={['invalid_code']} />
{/snippet}

<section class="panel setting">
	<div class="about">
		<h2>Two-factor authentication</h2>
		<div>
			{#if data.account.mfa_enabled}<Badge tone="ok">On</Badge>{:else}<Badge>Off</Badge>{/if}
		</div>
		<p>
			With it on, signing in also needs a code from an app on your phone or computer. Any authenticator app
			that supports time-based codes works.
		</p>
	</div>
	<div class="stack">
		{#if staff && !data.account.mfa_enabled}
			<Notice>
				<p>
					<strong>Moderation needs two-factor authentication.</strong> Your role can publish and hide other people's
					work, so a stolen sign-in alone must not be enough. The moderation pages open once it is on.
				</p>
			</Notice>
		{/if}

		{#if data.account.mfa_enabled}
			<h3>Turn it off</h3>
			<p>
				Enter a current code to turn it off.
				{#if staff}You lose access to moderation until it is on again.{/if}
			</p>
			<form
				method="POST"
				action="?/disable"
				class="stack"
				{@attach enhance(submit('Two-factor authentication is off', { reset: true }))}
			>
				{@render code()}
				<div><button class="danger">Turn off</button></div>
			</form>
		{:else if setup}
			<ol class="stack">
				<li>
					<p>Scan this with an authenticator app.</p>
					<svg
						viewBox="0 0 {setup.size} {setup.size}"
						role="img"
						aria-label="QR code with your two-factor key"
					>
						<path d={setup.path} />
					</svg>
				</li>
				<li class="stack">
					<p>If you cannot scan it, enter this key in the app.</p>
					<div class="row">
						<code>{setup.secret.replace(/(.{4})(?=.)/g, '$1 ')}</code>
						<Copy text={setup.secret} what="Key" />
					</div>
					<p class="muted">
						Keep the key somewhere safe. There are no recovery codes yet, and without the key or your device
						you cannot sign in.
					</p>
				</li>
				<li>
					<form
						method="POST"
						action="?/confirm"
						class="stack"
						{@attach enhance(submit('Two-factor authentication is on', { reset: true }))}
					>
						<p>Enter the code the app shows.</p>
						<input type="hidden" name="url" value={setup.url} />
						{@render code()}
						<div><button class="primary">Turn on</button></div>
					</form>
				</li>
			</ol>
		{:else}
			<Problem {problem} />
			<form method="POST" action="?/start" {@attach enhance(submit())}>
				<button class="primary">Set up two-factor</button>
			</form>
		{/if}
	</div>
</section>

<section class="panel setting">
	<div class="about">
		<h2>Where you are signed in</h2>
		<p>
			Sign out what you do not recognize or no longer use. We keep the name of the browser and system, but not
			the address or place.
		</p>
	</div>
	<div class="stack">
		<Problem problem={ending} />
		<ul aria-label="Where you are signed in">
			{#each data.sessions as session (session.id)}
				<li>
					<div>
						<h3>{nameOf(session)}</h3>
						<p class="muted">
							{#if !session.current}Used <time datetime={session.last_used_at}>
									{formatAgo(session.last_used_at)}
								</time>, signed{:else}Signed{/if}
							in <time datetime={session.created_at}>{formatDate(session.created_at)}</time>
						</p>
					</div>
					{#if session.current}
						<Badge tone="ok">This device</Badge>
					{:else}
						<form method="POST" action="?/end" {@attach enhance(submit(`Signed out ${nameOf(session)}`))}>
							<button class="danger" name="id" value={session.id}>
								Sign out<span class="visually-hidden"> {nameOf(session)}</span>
							</button>
						</form>
					{/if}
				</li>
			{/each}
		</ul>
		{#if data.sessions.length > 1}
			<form method="POST" action="?/end" {@attach enhance(submit('Signed out everywhere else'))}>
				<button
					class="danger"
					data-confirm="Sign out all other devices? You stay signed in here and have to sign in again there. API tokens keep working."
					data-action="Sign out all"
				>
					<Icon name="leave" />Sign out all other devices
				</button>
			</form>
		{/if}
	</div>
</section>

<section class="panel setting">
	<div class="about">
		<h2>What can get into your account</h2>
		<p>
			Every account you link can sign in here, and every API token can act for you. Keep only those you use.
		</p>
	</div>
	<div class="row">
		<a class="button" href="/settings/accounts"><Icon name="link" />Linked accounts</a>
		<a class="button" href="/settings/tokens"><Icon name="code" />API tokens</a>
	</div>
</section>

<style>
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	ul li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.9rem 0;
	}
	ul li + li {
		border-top: 1px solid var(--line);
	}
	ul li:first-child {
		padding-top: 0;
	}
	ul p {
		font-size: var(--small);
	}
	ol {
		padding-inline-start: 1.25rem;
	}
	svg {
		display: block;
		width: min(15rem, 100%);
		margin-top: 0.75rem;
		border-radius: var(--radius);
		/* Dark on light in both themes: many scanners cannot read the opposite. */
		background: #fff;
		fill: #000;
		shape-rendering: crispEdges;
	}
	code {
		overflow-wrap: anywhere;
	}
	.code {
		max-width: 14rem;
		font-size: 1.25rem;
		letter-spacing: 0.2em;
	}
</style>
