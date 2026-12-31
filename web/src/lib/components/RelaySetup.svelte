<script lang="ts">
	import { formatDate } from '#lib/content.ts';
	import { BUFFERS, setup } from '#lib/relay.ts';
	import Copy from './Copy.svelte';
	import Icon from './Icon.svelte';

	type Props = {
		site: string;
		address: string;
		code: string;
		until: string | null;
		/** Makes a new code. */ renew: () => unknown;
	};
	let { site, address, code, until, renew }: Props = $props();
	let command = $derived(setup(site, address, code));
</script>

<div class="stack">
	<p>
		Paste this into the terminal of the relay’s machine, which needs Docker. The code in it registers one
		relay{until ? ` and works until ${formatDate(until)}` : ''}.
	</p>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<pre tabindex="0">{command.compose}</pre>
	<div class="row">
		<Copy text={command.compose} what="Command" label="Copy the command" />
		<Copy text={code} what="Code" label="Copy only the code" />
		<button type="button" onclick={renew}>Make a new code</button>
	</div>
	<details>
		<summary>How it is updated<Icon name="down" /></summary>
		<p>
			By itself, within two hours of a new version. The updater may use Docker on that machine, which is as
			much as an administrator may. Without it, leave out <code>updater</code> and run this in the folder now and
			then:
		</p>
		<pre>docker compose pull && docker compose up -d</pre>
	</details>
	<details>
		<summary>Carry more at once<Icon name="down" /></summary>
		<p>
			Linux gives network programs small buffers. This allows larger ones; start the relay again after it.
		</p>
		<pre>{BUFFERS}</pre>
	</details>
	<details>
		<summary>Without Docker Compose<Icon name="down" /></summary>
		<p>It is not updated by itself then.</p>
		<pre>{command.run}</pre>
	</details>
</div>

<style>
	summary {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
	[open] > summary > :global(svg) {
		transform: rotate(180deg);
	}
	details > :global(* + *) {
		margin-top: 0.5rem;
	}
	pre {
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
		white-space: pre-wrap;
		word-break: break-word;
		max-height: 20rem;
		overflow-y: auto;
	}
</style>
