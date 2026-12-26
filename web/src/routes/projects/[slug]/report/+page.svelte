<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ReasonField from '#lib/components/ReasonField.svelte';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let failed = $derived(form && 'problem' in form ? form : undefined);
	let sent = $derived(form && 'sent' in form);
</script>

<Head title="Report {data.project.title}" />

<section class="stack narrow">
	<h2>Report this project</h2>
	<div role="status">
		{#if sent}
			<div class="panel stack">
				<p><strong>Thank you, the report was sent.</strong> A moderator will read it and decide.</p>
				<p><a class="button" href="/projects/{data.project.slug}">Back to the project</a></p>
			</div>
		{/if}
	</div>
	{#if !sent}
		<p>
			Tell us about malware, stolen work or anything else against the <a href="/legal/content-rules">
				content rules
			</a>. Moderators see your user name; the project's team does not.
		</p>
		<form method="POST" class="stack" {@attach enhance(submit())}>
			<Field label="Version" hint="Choose one if the problem is in a certain file">
				{#snippet control(attrs)}
					<Select
						name="version"
						label="Version"
						value={failed?.values?.version ?? ''}
						options={[
							{ value: '', label: 'The whole project' },
							...data.versions.map((v) => ({ value: v.id, label: v.version_number }))
						]}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<ReasonField
				label="What is wrong?"
				hint="Say what you saw and where. Links help."
				value={failed?.values?.reason}
				problem={failed?.problem}
			/>
			<Problem problem={failed?.problem} fields={['invalid_reason']} />
			<div><button>Send report</button></div>
		</form>
	{/if}
</section>

<style>
	[role='status']:empty {
		position: absolute;
	}
</style>
