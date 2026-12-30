<script lang="ts">
	import Graph from '#lib/components/Graph.svelte';
	import { size } from '#lib/fleet.ts';

	let { data } = $props();
</script>

<section class="stack" aria-labelledby="usage">
	<h2 id="usage">The last hour</h2>
	<div class="grid">
		<Graph
			title="Processor (100% is one core)"
			points={data.samples.map((s) => ({ at: s.at, value: s.cpu_percent }))}
			limit={data.server.cpu_percent || 100}
			say={(v) => `${Math.round(v)}%`}
		/>
		<Graph
			title="Memory, of {size(data.server.memory_mb * 2 ** 20)}"
			points={data.samples.map((s) => ({ at: s.at, value: s.memory_mb }))}
			limit={data.server.memory_mb}
			say={(v) => size(v * 2 ** 20)}
		/>
	</div>
</section>

<style>
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1rem;
	}
</style>
