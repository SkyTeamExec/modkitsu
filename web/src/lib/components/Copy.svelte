<script lang="ts">
	import { toast } from '#lib/toast.svelte.ts';
	import Icon from './Icon.svelte';
	// `what` names it for the confirmation, `of` tells several buttons on a page apart.
	let { text, what, of = '', label }: { text: string; what: string; of?: string; label?: string } = $props();

	async function copy() {
		try {
			await navigator.clipboard.writeText(text);
			toast(`${what} copied`);
		} catch {
			toast('Your browser blocked copying. Select the text instead.');
		}
	}
</script>

<button type="button" class="needs-js" onclick={copy}>
	<Icon name="copy" />{#if label}{label}{:else}Copy<span class="visually-hidden"> {what} {of}</span>{/if}
</button>
