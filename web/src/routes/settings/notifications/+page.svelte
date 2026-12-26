<script lang="ts">
	import { enhance } from '$app/forms';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	const kinds = {
		new_version: 'New versions of projects you follow',
		comment: 'Comments on your projects',
		decision: 'Moderation decisions about your projects',
		security: 'Something you downloaded turns out to be malicious',
		revenue: 'Settled revenue'
	};
</script>

<svelte:head><title>Notification settings | ModKitsu</title></svelte:head>

<section class="stack">
	<h2>What you hear about</h2>
	<p class="narrow">
		The inbox is on this site. Email needs your address, which ModKitsu does not collect yet, so no email is
		sent for now.
	</p>
	<form method="POST" class="stack" {@attach enhance(submit('Preferences saved'))}>
		<Table caption="Notifications" columns={['About', 'Inbox', 'Email']} items={data.preferences}>
			{#snippet row(p)}
				<td>{kinds[p.kind]}</td>
				<td>
					<input
						type="checkbox"
						role="switch"
						name="inbox-{p.kind}"
						checked={p.inbox}
						aria-label="Inbox: {kinds[p.kind]}"
					/>
				</td>
				<td>
					<input
						type="checkbox"
						role="switch"
						name="email-{p.kind}"
						checked={p.email}
						aria-label="Email: {kinds[p.kind]}"
					/>
				</td>
			{/snippet}
		</Table>
		<Problem problem={form?.problem} />
		<div><button class="primary">Save preferences</button></div>
	</form>
</section>
