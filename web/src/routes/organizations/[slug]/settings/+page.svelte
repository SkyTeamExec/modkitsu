<script lang="ts">
	import { enhance } from '$app/forms';
	import Danger from '#lib/components/Danger.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import OrganizationFields from '#lib/components/OrganizationFields.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Upload from '#lib/components/Upload.svelte';
	import { submit } from '#lib/form.ts';
	import { poll } from '#lib/poll.ts';

	let { data, form } = $props();
	let o = $derived(data.organization);
	let details = $derived(form && 'details' in form ? form.details : undefined);
	// Catalog hears of an upload a moment after it is complete.
	let sent = $state('');
	let waiting = $derived(!!sent && sent !== o.sha512);
	$effect(() => {
		if (waiting) return poll(1500);
	});
</script>

<Head title="Manage {o.name}" />

{#if data.role}
	<section class="panel stack">
		<h2>Details</h2>
		<form method="POST" action="?/details" class="stack" {@attach enhance(submit('Details saved'))}>
			<OrganizationFields values={details?.values ?? o} problem={details?.problem} />
			<Problem problem={details?.problem} fields={['invalid_name', 'invalid_summary']} />
			<div><button class="primary">Save details</button></div>
		</form>
	</section>
	<section class="panel stack">
		<h2>Picture</h2>
		<p role="status" class={{ 'visually-hidden': !waiting }}>{waiting ? 'Adding the picture' : ''}</p>
		<Upload
			label="New picture"
			hint="PNG, JPEG or WebP, up to 5 MiB. It is cut to a square."
			accept="image/png,image/jpeg,image/webp"
			fields={{}}
			onuploaded={(sha512) => (sent = sha512)}
		/>
	</section>
{/if}

{#if data.role === 'owner' || data.moderates}
	<Danger
		title="Dissolve the organization"
		lead="This cannot be undone."
		points={[
			'Its page disappears.',
			'Its members lose the roles they have through it.',
			'The projects stay with their own teams; one without a team goes to an owner of the organization.'
		]}
	>
		<form method="POST" action="?/dissolve" class="stack" {@attach enhance(submit('Organization dissolved'))}>
			<Problem problem={form && 'dissolve' in form ? form.dissolve : undefined} />
			<div>
				<button
					class="destroy"
					data-confirm="Dissolve {o.name}? This cannot be undone."
					data-action="Dissolve"
				>
					<Icon name="trash" />Dissolve {o.name}
				</button>
			</div>
		</form>
	</Danger>
{/if}

<style>
	section.stack {
		gap: 1rem;
	}
</style>
