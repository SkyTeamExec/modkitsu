<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	const scopes = [
		['profile:read', 'Read your profile'],
		['project:read', 'Read your projects, also drafts'],
		['project:write', 'Create and edit projects'],
		['version:write', 'Upload and submit versions'],
		['skin:write', 'Add, wear and delete skins'],
		['player:write', 'Get your name to play offline with']
	];
	const here = ['invalid_name', 'invalid_scopes', 'invalid_expiry'];
	let values = $derived(form && 'values' in form ? form.values : undefined);
	let created = $derived(form && 'created' in form ? form.created : undefined);
	let noScope = $derived(at(form?.problem, 'invalid_scopes'));
</script>

<Head title="API tokens" />

<section class="panel setting">
	<div class="about">
		<h2>API tokens</h2>
		<p>
			A token lets a script or build server use the API as you. The launcher makes one when you sign in there.
			Tokens cannot change your account, teams or moderation.
		</p>
	</div>
	<div class="stack">
		<div role="status">
			{#if created}
				<Notice>
					<div class="stack">
						<p>
							<strong>Copy the token "{created.name}" now.</strong> We keep only a hash and cannot show it again.
						</p>
						<div class="row"><code>{created.token}</code> <Copy text={created.token} what="Token" /></div>
					</div>
				</Notice>
			{/if}
		</div>
		{#if data.tokens.length}
			<Parts items={data.tokens} name="tokens" label="Pages of tokens">
				{#snippet children(shown)}
					<ul aria-label="Your API tokens">
						{#each shown as token (token.id)}
							<li>
								<div>
									<h3>{token.name}</h3>
									<p class="scopes">
										{#each token.scopes as scope (scope)}<code>{scope}</code>
										{/each}
									</p>
									<p class="muted">
										{#if Date.parse(token.expires_at) < Date.now()}<Badge tone="bad">Expired</Badge>
										{:else}Expires <time datetime={token.expires_at}>
												{formatDate(token.expires_at)}
											</time>,{/if}
										{#if token.last_used_at}last used
											<time datetime={token.last_used_at}>{formatDate(token.last_used_at)}</time>
										{:else}never used{/if}
									</p>
								</div>
								<form method="POST" action="?/revoke" {@attach enhance(submit('Token revoked'))}>
									<button
										class="danger"
										name="id"
										value={token.id}
										data-confirm="Revoke “{token.name}”? What uses it stops working at once."
										data-action="Revoke"
									>
										Revoke<span class="visually-hidden"> {token.name}</span>
									</button>
								</form>
							</li>
						{/each}
					</ul>
				{/snippet}
			</Parts>
		{:else}
			<p class="muted">You have no tokens.</p>
		{/if}
	</div>
</section>

<section class="panel setting">
	<div class="about">
		<h2>New token</h2>
		<p>It is shown once, right after you create it. Give it only what it needs.</p>
	</div>
	<form method="POST" action="?/create" class="stack" {@attach enhance(submit('', { reset: true }))}>
		<Field
			label="Name"
			hint="What will use it, for example a build server"
			error={at(form?.problem, 'invalid_name')}
		>
			{#snippet control(attrs)}
				<input name="name" maxlength="100" required value={values?.name ?? ''} {...attrs} />
			{/snippet}
		</Field>
		<fieldset aria-describedby={noScope && 'scope-error'}>
			<legend>What it may do</legend>
			{#each scopes as [scope, text] (scope)}
				<label class="choice">
					<input
						type="checkbox"
						name="scope"
						value={scope}
						checked={values?.scopes.some((s) => s === scope)}
						aria-invalid={noScope ? true : undefined}
					/>
					<span>{text} <code class="muted">{scope}</code></span>
				</label>
			{/each}
			{#if noScope}<p class="error" id="scope-error">Choose at least one.</p>{/if}
		</fieldset>
		<Field label="Expires after" error={at(form?.problem, 'invalid_expiry')}>
			{#snippet control(attrs)}
				<Select
					name="days"
					label="Expires after"
					value={values?.days ?? '90'}
					options={[
						{ value: '30', label: '30 days' },
						{ value: '90', label: '90 days' },
						{ value: '365', label: '1 year' }
					]}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<Problem problem={form?.problem} fields={here} />
		<div><button class="primary">Create token</button></div>
	</form>
</section>

<style>
	[role='status']:empty {
		position: absolute;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.9rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li:first-child {
		padding-top: 0;
	}
	li > div {
		display: grid;
		gap: 0.3rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	h3 {
		font-size: 1rem;
		font-weight: 500;
	}
	li p {
		font-size: var(--small);
	}
	.scopes {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
	}
	.scopes code {
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
	}
	.row code {
		overflow-wrap: anywhere;
	}
</style>
