<script lang="ts">
	import { upload, type Progress } from '#lib/upload.ts';
	import { play } from '#lib/motion.ts';
	import FileDrop from './FileDrop.svelte';
	import Field from './Field.svelte';
	import Problem from './Problem.svelte';
	let {
		label,
		hint,
		accept,
		fields,
		onuploaded
	}: {
		label: string;
		hint: string;
		accept: string;
		fields: Record<string, string>;
		onuploaded: (sha512: string) => void;
	} = $props();

	let files = $state<FileList>();
	let box: HTMLElement;
	let chosen = $derived(files?.[0]);
	let preview = $state('');
	$effect(() => {
		if (!chosen) return;
		play(box, { transform: ['scale(0.97)', 'scale(1)'] }, 'soft');
		if (!chosen.type.startsWith('image/')) return;
		const url = URL.createObjectURL(chosen);
		preview = url;
		return () => {
			URL.revokeObjectURL(url);
			preview = '';
		};
	});
	let progress = $state<Progress>();
	let failure = $state('');
	// Changing the percentage alone would be read out over and over.
	let step = $derived(progress?.text);

	async function send(e: SubmitEvent) {
		e.preventDefault();
		const form = e.currentTarget as HTMLFormElement;
		const file = files?.[0];
		if (!file || progress) return;
		failure = '';
		try {
			const sha512 = await upload(file, fields, (now) => (progress = now));
			form.reset();
			onuploaded(sha512);
		} catch (cause) {
			failure = (cause instanceof Error && cause.message) || 'The upload did not work. Try again soon.';
		}
		progress = undefined;
	}
</script>

<form class="needs-js" onsubmit={send} aria-busy={progress ? true : undefined}>
	<Field {label} {hint}>
		{#snippet control(attrs)}
			<div bind:this={box}>
				<FileDrop {accept} required {preview} bind:files {...attrs} />
			</div>
		{/snippet}
	</Field>
	<button disabled={!!progress}>Upload<span class="visually-hidden"> {label.toLowerCase()}</span></button>
	{#if progress}<progress max="100" value={progress.percent} aria-label={step}></progress>{/if}
	<p role="status">{step}</p>
	<Problem problem={failure ? { code: '', detail: failure } : undefined} />
</form>
<p class="no-js">Uploading needs JavaScript, because the file goes straight to our storage.</p>

<style>
	form {
		display: grid;
		gap: 0.75rem;
	}
	button {
		justify-self: start;
	}
	[role='status']:empty {
		position: absolute;
	}
</style>
