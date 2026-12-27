<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Mark from '#lib/components/Mark.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { TYPES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { categoryName, grouped, offered } from '#lib/tags.ts';

	let { data, form } = $props();
	const most = 3;
	let p = $derived(data.project);
	let categories = $derived(
		// One that an administrator took from this type stays until the project drops it.
		data.categories.filter((c) => offered([c], p.type).length || p.categories.includes(c.id))
	);
	// What is chosen now; starts over whenever the saved project changes.
	let chosen = $derived([...p.categories]);
	let featured = $derived([...p.featured_categories]);
	let shown = $derived(featured.filter((id) => chosen.includes(id)));
	const note = (id: string) => p.disclosures.find((d) => d.id === id)?.note;
</script>

<Head title="Tags of {p.title}" />

<form method="POST" action="?/categories" class="stack panel" {@attach enhance(submit('Categories saved'))}>
	<fieldset aria-describedby="categories-hint">
		<legend>Categories</legend>
		<p class="muted" id="categories-hint">
			Choose all that fit what your {TYPES[p.type].one.toLowerCase()} is about. People filter by them.
		</p>
		{#if categories.length}
			{#each grouped(categories) as [heading, list] (heading)}
				<div role="group" aria-label={heading || 'Category'}>
					{#if heading}<h3>{heading}</h3>{/if}
					<div class="choices">
						{#each list as c (c.id)}
							<label class="choice">
								<input type="checkbox" name="category" value={c.id} bind:group={chosen} />
								<Mark svg={c.icon} />{c.name}
							</label>
						{/each}
					</div>
				</div>
			{/each}
		{:else}
			<p>There are no categories for this type of project.</p>
		{/if}
	</fieldset>
	<fieldset aria-describedby="featured-hint">
		<legend>Featured categories <span class="muted">{shown.length}/{most}</span></legend>
		<p class="muted" id="featured-hint">
			{chosen.length
				? `Up to ${most} of your categories, shown before the others.`
				: 'Choose categories first, then up to three of them to show before the others.'}
		</p>
		<div class="picks">
			{#each chosen as id (id)}
				<label>
					<input
						type="checkbox"
						name="featured"
						value={id}
						bind:group={featured}
						disabled={shown.length >= most && !featured.includes(id)}
					/>{categoryName(id)}
				</label>
			{/each}
		</div>
	</fieldset>
	<Problem problem={form && 'categories' in form ? form.categories : undefined} />
	<div><button class="primary">Save categories</button></div>
</form>

<form method="POST" action="?/disclosures" class="stack panel" {@attach enhance(submit('Disclosures saved'))}>
	<fieldset aria-describedby="disclosures-hint">
		<legend>Content disclosures</legend>
		<p class="muted" id="disclosures-hint">
			Say what people should know before they download. It stands on the project page, and moderators see it.
		</p>
		<ul>
			{#each data.listed as d (d.id)}
				<li>
					<label class="choice">
						<input type="checkbox" name="disclosure" value={d.id} checked={note(d.id) !== undefined} />
						<Mark svg={d.icon} />
						<span><strong>{d.name}</strong> <span class="muted">{d.description}</span></span>
					</label>
					<input
						name="note-{d.id}"
						maxlength="500"
						aria-label="More about: {d.name}"
						placeholder="What exactly? Optional"
						value={note(d.id) ?? ''}
					/>
				</li>
			{/each}
		</ul>
	</fieldset>
	<Problem problem={form && 'disclosures' in form ? form.disclosures : undefined} />
	<div><button class="primary">Save disclosures</button></div>
</form>

<style>
	legend {
		margin-bottom: 0.25rem;
		font-size: 1.375rem;
		letter-spacing: -0.02em;
	}
	h3 {
		margin-top: 1.5rem;
		font-size: 1rem;
	}
	.choices,
	.picks,
	ul {
		margin-top: 0.9rem;
	}
	.choices {
		grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
		gap: 0.35rem 1rem;
	}
	.picks label:has(:disabled) {
		opacity: 0.55;
		cursor: default;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		padding: 0.6rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	/* The note belongs to a disclosure that is on. */
	li > input {
		max-width: 40rem;
		margin: 0.5rem 0 0 1.85rem;
		width: calc(100% - 1.85rem);
	}
	li:not(:has(:checked)) > input {
		display: none;
	}
</style>
