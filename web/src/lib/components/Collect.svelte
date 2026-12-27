<script lang="ts">
	import { enhance } from '$app/forms';
	import { projectCount, SEEN } from '#lib/collections.ts';
	import { stay } from '#lib/form.ts';
	import type { Collection } from '#lib/shapes.ts';
	import Icon from './Icon.svelte';
	// The collections of the visitor, each of which takes or gives up the project at once.
	let { slug, collections }: { slug: string; collections: Collection[] } = $props();
	let to = $derived(`/projects/${slug}/save`);
	const id = $props.id();
</script>

<div class="stack">
	{#if collections.length}
		<form method="POST" action="{to}?/toggle" {@attach enhance(stay())}>
			<ul>
				{#each collections as c (c.id)}
					<li>
						<button name={c.has_project ? 'drop' : 'keep'} value={c.id} aria-pressed={c.has_project}>
							<span class="box">
								{#if c.has_project}<Icon name="check" />{/if}
							</span>
							<span class="name">{c.name}</span>
							<span class="muted"><Icon name={SEEN[c.visibility].icon} />{projectCount(c.projects)}</span>
						</button>
					</li>
				{/each}
			</ul>
		</form>
	{:else}
		<p>A collection keeps projects together: for a server, a modpack, or to share with friends.</p>
	{/if}
	<form
		method="POST"
		action="{to}?/create"
		class="new"
		{@attach enhance(stay('Saved to the new collection'))}
	>
		<label for={id}>New collection</label>
		<div>
			<input {id} name="name" required maxlength="64" autocomplete="off" placeholder="Name" />
			<button class="primary">Create and save</button>
		</div>
		<p class="muted">It is private until you change that in your library.</p>
	</form>
</div>

<style>
	ul {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.35rem;
		max-height: min(22rem, 45vh);
		padding: 3px;
		overflow-y: auto;
		list-style: none;
	}
	li button {
		justify-content: start;
		gap: 0.8rem;
		width: 100%;
		min-height: 3rem;
		padding: 0 0.9rem;
		border-color: var(--line);
		border-radius: 0.7rem;
		font-weight: 400;
		text-align: start;
	}
	li button[aria-pressed='true'] {
		border-color: var(--line-strong);
		background: var(--hover);
	}
	.box {
		display: grid;
		flex: none;
		place-items: center;
		width: 1.35rem;
		height: 1.35rem;
		border: 2px solid var(--line-strong);
		border-radius: 0.3rem;
	}
	[aria-pressed='true'] .box {
		border-color: var(--accent);
		background: var(--accent);
		color: var(--on-accent);
	}
	.name {
		flex: 1;
		overflow: hidden;
		font-weight: 500;
		text-overflow: ellipsis;
	}
	.muted {
		display: inline-flex;
		flex: none;
		align-items: center;
		gap: 0.4rem;
		font-size: var(--small);
	}
	.new {
		padding-top: 1.25rem;
		border-top: 1px solid var(--line);
	}
	label {
		font-size: var(--small);
		font-weight: 500;
	}
	.new div {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		margin-block: 0.35rem;
	}
	.new input {
		flex: 1 1 12rem;
		width: auto;
	}
</style>
