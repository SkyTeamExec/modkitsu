<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import OrganizationFields from '#lib/components/OrganizationFields.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { at, submit } from '#lib/form.ts';

	let { form } = $props();
	const fields = ['invalid_slug', 'slug_taken', 'invalid_name', 'invalid_summary'];
</script>

<Head title="New organization" />

<div class="stack">
	<h1>New organization</h1>
	<div class="split">
		<form method="POST" class="stack panel" {@attach enhance(submit('Organization created'))}>
			<Field
				label="Address"
				hint="The end of the page's link: 3 to 64 small letters, digits and hyphens. Cannot be changed later."
				error={at(form?.problem, 'invalid_slug', 'slug_taken')}
			>
				{#snippet control(attrs)}
					<input
						name="slug"
						minlength="3"
						maxlength="64"
						pattern="[a-z0-9\-]+"
						title="small letters, digits and hyphens"
						required
						autocomplete="off"
						autocapitalize="none"
						spellcheck="false"
						placeholder="cave-builders"
						value={form?.values.slug ?? ''}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<OrganizationFields values={form?.values} problem={form?.problem} />
			<Problem problem={form?.problem} {fields} />
			<div><button class="primary">Create organization</button></div>
		</form>
		<aside class="panel" aria-labelledby="next">
			<h2 id="next">What happens next</h2>
			<ol>
				<li>You are its owner and invite the others.</li>
				<li>You bring in projects that you own.</li>
				<li>Everybody in it gets their role in all of these projects.</li>
			</ol>
		</aside>
	</div>
</div>

<style>
	ol {
		display: grid;
		gap: 0.75rem;
		margin-top: 0.9rem;
		padding-inline-start: 1.2rem;
	}
</style>
