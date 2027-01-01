<script lang="ts" module>
	/** The id of one that everybody can have. */
	export const GIVEN = 'given';
	export type Cape = { id: string; name: string; active: boolean; pixels: Pixels };
</script>

<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { back } from './picture.ts';
	import type { Pixels } from './skin.ts';
	// Chooses the cape that is worn, or none.
	type Props = {
		capes: Cape[];
		label: string;
		disabled?: boolean;
		onwear: (cape: Cape | null) => unknown;
		onremove?: (cape: Cape) => unknown;
	};
	let { capes, label, disabled = false, onwear, onremove }: Props = $props();
	const group = $props.id();
	let worn = $derived(capes.find((c) => c.active)?.id ?? '');
</script>

<div class="capes" role="radiogroup" aria-label={label}>
	{#each [null, ...capes] as cape (cape?.id ?? '')}
		<div class="card">
			<label>
				<!-- What is worn decides, not the click: it can be refused. -->
				<input
					class="visually-hidden"
					type="radio"
					name={group}
					{disabled}
					checked={worn === (cape?.id ?? '')}
					onclick={(e) => {
						e.preventDefault();
						if (worn !== (cape?.id ?? '')) onwear(cape);
					}}
				/>
				{#if cape}<canvas width="10" height="16" {@attach (canvas) => back(canvas, cape.pixels)}></canvas>
				{:else}<span class="none"><Icon name="close" /></span>{/if}
				{cape?.name ?? 'No cape'}
			</label>
			{#if cape && onremove && cape.id !== GIVEN}
				<button
					type="button"
					class="quiet danger"
					{disabled}
					aria-label="Delete {cape.name}"
					title="Delete"
					onclick={() => onremove(cape)}
				>
					<Icon name="trash" />
				</button>
			{/if}
		</div>
	{/each}
</div>

<style>
	.capes {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
		gap: 0.75rem;
	}
	.card {
		position: relative;
		display: grid;
	}
	.card button {
		position: absolute;
		inset: 0.25rem 0.25rem auto auto;
	}
	label {
		position: relative;
		display: grid;
		align-content: start;
		justify-items: center;
		gap: 0.6rem;
		padding: 1rem 0.5rem 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		text-align: center;
		overflow-wrap: anywhere;
		cursor: pointer;
	}
	label:hover {
		background: var(--hover);
	}
	label:has(:checked) {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	label:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	canvas,
	.none {
		width: 3.75rem;
		height: 6rem;
		image-rendering: pixelated;
	}
	.none {
		display: grid;
		place-items: center;
		border: 1px dashed var(--line-strong);
		color: var(--ink-2);
	}
</style>
