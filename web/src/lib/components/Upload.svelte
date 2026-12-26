<script lang="ts">
	import { upload, type Progress } from '#lib/upload.ts';
	import { formatBytes } from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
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
	let over = $state(false);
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
			<!-- The field covers the whole box, so a file can also be dropped anywhere on it. -->
			<div class={['drop', { over }]} bind:this={box}>
				<input
					type="file"
					{accept}
					required
					bind:files
					{...attrs}
					ondragenter={() => (over = true)}
					ondragleave={() => (over = false)}
					ondrop={() => (over = false)}
				/>
				{#if preview}<img src={preview} alt="" />{:else}<Icon name="upload" />{/if}
				<span>
					{#if chosen}<strong>{chosen.name}</strong> {formatBytes(chosen.size)}
					{:else}<strong>Choose a file</strong> or drop it here{/if}
				</span>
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
	.drop {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.9rem;
		min-height: 5rem;
		padding: 0.75rem 1.1rem;
		border: 2px dashed var(--line-strong);
		border-radius: var(--radius-lg);
		background: var(--surface);
		color: var(--ink-2);
		overflow-wrap: anywhere;
	}
	.drop:hover,
	.over {
		border-color: var(--accent);
		background: var(--hover);
	}
	.drop:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	.drop input {
		position: absolute;
		inset: 0;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	.drop strong {
		color: var(--ink);
	}
	.drop > :global(svg) {
		width: 1.75rem;
		height: 1.75rem;
	}
	img {
		width: 3.5rem;
		height: 3.5rem;
		border-radius: var(--radius);
		object-fit: cover;
	}
	[role='status']:empty {
		position: absolute;
	}
</style>
