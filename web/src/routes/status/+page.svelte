<script lang="ts">
	import Head from '#lib/components/Head.svelte';

	let { data } = $props();
	let down = $derived(data.parts.filter((p) => !p.up).length + data.relays.filter((r) => !r.online).length);
	const regions = new Intl.DisplayNames('en', { type: 'region' });
</script>

<Head title="Status" />

<div class="stack page">
	<h1>Status</h1>
	<p>
		<strong>{down ? 'Something is not working.' : 'Everything is working.'}</strong>
		<span class="muted">
			Checked at {new Date(data.checked).toISOString().slice(11, 16)} UTC; reload for the latest.
		</span>
	</p>
	<section class="stack" aria-labelledby="parts">
		<h2 id="parts">Site</h2>
		<ul class="panel">
			{#each data.parts as part (part.name)}
				<li>{part.name}<span class={part.up ? 'up' : 'down'}>{part.up ? 'Working' : 'Not working'}</span></li>
			{/each}
		</ul>
	</section>
	{#if data.relays.length}
		<section class="stack" aria-labelledby="relays">
			<h2 id="relays">Relays</h2>
			<ul class="panel">
				{#each data.relays as relay, i (i)}
					<li>
						Relay {i + 1}{relay.country ? `, ${regions.of(relay.country)}` : ''}
						<span class={relay.online ? 'up' : 'down'}>{relay.online ? 'Working' : 'Not working'}</span>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
</div>

<style>
	.page {
		max-width: 40rem;
		margin-inline: auto;
	}
	h2 {
		font-size: 1.125rem;
	}
	ul {
		padding: 0.25rem 1.25rem;
		list-style: none;
	}
	li {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding-block: 0.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.up {
		color: var(--ok);
	}
	.down {
		color: var(--bad);
	}
</style>
