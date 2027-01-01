<script lang="ts">
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import FileDrop from '#lib/components/FileDrop.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';
	import { LOG_MOST, tail } from '#lib/log.ts';

	let { form } = $props();
	let title = $derived(form?.title ?? '');
	let text = $derived(form?.text ?? '');
	/** The end of a long log is where it went wrong. */
	async function choose(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		if (!file) return;
		text = tail(await file.slice(-2 * LOG_MOST).text());
		title ||= file.name.slice(0, 100);
	}
</script>

<Head title="Share a log" />

<div class="stack page">
	<h1>Share a log</h1>
	<p>
		Of the game or of a server. Tokens, mail addresses, internet addresses and the name in your folders are
		left out. Whoever has the link can read it, and it is deleted after three months.
	</p>
	<Problem problem={form?.problem} />
	<!-- multipart: urlencoded would make a log up to three times as large on the way. -->
	<form
		class="stack"
		method="POST"
		action="?/share"
		enctype="multipart/form-data"
		{@attach enhance(submit())}
	>
		<div class="needs-js">
			<Field label="File" hint="logs/latest.log, or a crash report">
				{#snippet control(own)}<FileDrop accept=".log,.txt" onchange={choose} {...own} />{/snippet}
			</Field>
		</div>
		<Field label="Title">
			{#snippet control(own)}<input
					name="title"
					required
					maxlength="100"
					bind:value={title}
					{...own}
				/>{/snippet}
		</Field>
		<Field label="Log" hint="Or paste it here">
			{#snippet control(own)}
				<textarea
					name="text"
					required
					rows="14"
					maxlength={LOG_MOST}
					spellcheck="false"
					bind:value={text}
					{...own}></textarea>
			{/snippet}
		</Field>
		<div><button class="primary">Share</button></div>
	</form>
</div>

<style>
	.page {
		max-width: 48rem;
		margin-inline: auto;
	}
	textarea {
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
	}
</style>
