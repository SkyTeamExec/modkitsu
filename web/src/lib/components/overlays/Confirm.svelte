<script lang="ts">
	import { play } from '#lib/motion.ts';
	// A form whose button has `data-confirm` asks before it is sent. Without JavaScript it is sent
	// at once, as every form here can only undo or remove what its owner may.
	let dialog: HTMLDialogElement;
	let question = $state('');
	let action = $state('');
	let form: HTMLFormElement | undefined;
	let button: HTMLButtonElement | undefined;
	let agreed = false;

	function ask(e: SubmitEvent) {
		const submitter = e.submitter as HTMLButtonElement | null;
		if (agreed || !submitter?.dataset.confirm) return;
		e.preventDefault();
		// Before `enhance` hears of it.
		e.stopImmediatePropagation();
		form = e.target as HTMLFormElement;
		button = submitter;
		question = submitter.dataset.confirm;
		action = submitter.dataset.action ?? submitter.textContent!.trim();
		dialog.showModal();
		play(
			dialog,
			{ opacity: [0, 1], transform: ['translateY(24px) scale(0.94)', 'translateY(0px) scale(1)'] },
			'soft'
		);
	}
	function go() {
		dialog.close();
		agreed = true;
		form?.requestSubmit(button);
		agreed = false;
	}
</script>

<svelte:document onsubmitcapture={ask} />
<dialog bind:this={dialog} aria-labelledby="confirm-question" closedby="any">
	<h2 id="confirm-question">{question}</h2>
	<div>
		<button type="button" onclick={() => dialog.close()}>Cancel</button>
		<button type="button" class="danger" onclick={go}>{action}</button>
	</div>
</dialog>

<style>
	dialog {
		width: min(26rem, 100vw - 2rem);
		margin: auto;
		padding: 1.5rem;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		box-shadow: var(--shadow);
		color: inherit;
	}
	dialog::backdrop {
		background: rgb(var(--veil) / 0.55);
	}
	h2 {
		font-size: 1.1875rem;
		letter-spacing: -0.01em;
	}
	div {
		display: flex;
		justify-content: flex-end;
		gap: 0.6rem;
		margin-top: 1.5rem;
	}
</style>
