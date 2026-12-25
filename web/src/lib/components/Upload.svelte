<script lang="ts">
	import { upload, type Progress } from '#lib/upload.ts';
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
		{#snippet control(attrs)}<input type="file" {accept} required bind:files {...attrs} />{/snippet}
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
	progress {
		width: 100%;
		accent-color: var(--accent);
	}
	[role='status']:empty {
		position: absolute;
	}
</style>
