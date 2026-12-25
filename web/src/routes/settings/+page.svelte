<script lang="ts">
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<svelte:head><title>Account settings | ModKitsu</title></svelte:head>

<section class="stack narrow">
	<h2>Profile</h2>
	<dl class="panel">
		<div>
			<dt>User name</dt>
			<dd>{data.account.username}</dd>
		</div>
		<div>
			<dt>Display name</dt>
			<dd>{data.account.display_name || 'None'}</dd>
		</div>
		<div>
			<dt>Role</dt>
			<dd>{data.account.role}</dd>
		</div>
	</dl>
	<p class="muted">
		These names were taken from GitHub or Discord when you first signed in. They cannot be changed here yet.
	</p>
</section>

<section class="stack narrow">
	<h2>Your data</h2>
	<p>A JSON file with what your account holds: profile, sign-in providers, sessions and API tokens.</p>
	<p>
		<a class="button" href="/v1/me/export" data-sveltekit-reload>
			<Icon name="download" />Download your data
		</a>
	</p>
</section>

<section class="stack narrow">
	<h2>Delete account</h2>
	<p>
		This signs you out everywhere and removes your names, sign-in providers, two-factor key and API tokens. It
		cannot be undone.
	</p>
	<p>
		<strong>Your projects stay online.</strong> Make somebody else an owner first if they should be looked after.
	</p>
	<form method="POST" action="?/delete" class="stack" {@attach enhance(submit('Account deleted'))}>
		<Field label="Write your user name to confirm" error={at(form?.problem, 'invalid_confirm')}>
			{#snippet control(attrs)}
				<input name="confirm" autocomplete="off" autocapitalize="none" required {...attrs} />
			{/snippet}
		</Field>
		<Problem problem={form?.problem} fields={['invalid_confirm']} />
		<div><button class="danger">Delete account</button></div>
	</form>
</section>

<style>
	section + section {
		margin-top: 1.25rem;
	}
	dl {
		padding-block: 0.4rem;
	}
	dl div {
		display: grid;
		grid-template-columns: 8rem minmax(0, 1fr);
		padding: 0.5rem 0;
	}
	dl div + div {
		border-top: 1px solid var(--line);
	}
	dt {
		color: var(--ink-2);
	}
</style>
