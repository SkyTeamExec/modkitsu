<script lang="ts">
	import { at } from '#lib/form.ts';
	import Field from './Field.svelte';
	import Suggest from './Suggest.svelte';
	type Values = { title: string; summary: string; license: string; body_md: string };
	let { values, problem }: { values?: Partial<Values>; problem?: { code: string; detail: string } } =
		$props();
	const licenses = [
		...['MIT', 'Apache-2.0', 'GPL-3.0-only', 'LGPL-3.0-only', 'MPL-2.0', 'CC-BY-4.0', 'CC0-1.0', 'ARR']
	];
</script>

<Field label="Title" error={at(problem, 'invalid_title')}>
	{#snippet control(attrs)}
		<input name="title" maxlength="100" required value={values?.title ?? ''} {...attrs} />
	{/snippet}
</Field>
<Field
	label="Summary"
	hint="One or two sentences, shown in search results"
	error={at(problem, 'invalid_summary')}
>
	{#snippet control(attrs)}
		<input name="summary" maxlength="300" required value={values?.summary ?? ''} {...attrs} />
	{/snippet}
</Field>
<Field
	label="License"
	hint="An SPDX identifier such as MIT, or ARR for all rights reserved"
	error={at(problem, 'invalid_license')}
>
	{#snippet control(attrs)}
		<Suggest
			name="license"
			label="Licenses"
			options={licenses}
			maxlength={64}
			required
			value={values?.license ?? ''}
			{...attrs}
		/>
	{/snippet}
</Field>
<Field
	label="Description"
	hint="Markdown. Show an image with ![What it shows](https://address-of-the-image)."
	error={at(problem, 'invalid_body')}
>
	{#snippet control(attrs)}
		<textarea name="body_md" rows="14" value={values?.body_md ?? ''} {...attrs}></textarea>
	{/snippet}
</Field>
