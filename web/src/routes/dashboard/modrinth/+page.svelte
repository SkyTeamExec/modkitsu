<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import type { Card } from '#lib/server/cards.ts';
	import { at, submit, takes } from '#lib/form.ts';

	let { data, form } = $props();
	let copied = $derived(form && 'copied' in form ? form.copied : undefined);
	let failed = $derived(form && 'problem' in form ? form : undefined);
	let copies = $derived(Object.fromEntries(data.projects?.map((p) => [p.id, p.copied_to]) ?? []));
	const slugProblems = ['invalid_slug', 'slug_taken', 'slug_at_modrinth'];
	// The address is the one at Modrinth. Only when that cannot be had here, its owner chooses another.
	let taken = $derived(slugProblems.includes(failed?.problem?.code ?? '') ? failed : undefined);
	let one = $derived(data.projects?.find((p) => p.id === taken?.id));
	let choosing = $derived(!!one);
	const lead = ({ id }: Card) => ({
		href: copies[id] ? `/dashboard/${copies[id]}/versions` : `https://modrinth.com/project/${id}`
	});
	const count = (n: number) => `${n} ${n === 1 ? 'version' : 'versions'}`;
</script>

<Head title="Copy from Modrinth" />

<div class="stack">
	<h1>Copy from Modrinth</h1>
	<div role="status">
		{#if copied}
			<Notice>
				<p>
					<strong>{copied.title} is copied, with {count(copied.versions)}.</strong> The files follow in the
					next minutes.
					<a href="/dashboard/{copied.slug}/versions">Open the project</a>
				</p>
				{#if copied.left_out}
					<p>
						{count(copied.left_out)}
						{copied.left_out === 1 ? 'was' : 'were'} left out: we copy the 50 newest that name a loader and a Minecraft
						version ModKitsu knows.
						{#if copied.unknown.length}Not known here: {copied.unknown.slice(0, 10).join(', ')}{copied.unknown
								.length > 10
								? ' and more'
								: ''}.{/if}
					</p>
				{/if}
			</Notice>
		{/if}
	</div>
	{#if !taken}<Problem problem={failed?.problem} />{/if}
	<div class="split">
		<div class="stack">
			{#if data.projects?.length}
				<h2 class="visually-hidden">Projects at Modrinth</h2>
				<ProjectList items={data.projects} cards {lead}>
					{#snippet action(item)}
						{#if copies[item.id]}
							<a class="button" {...lead(item)}>
								Open the copy<span class="visually-hidden"> of {item.title}</span>
							</a>
						{:else}
							<form method="POST" {@attach enhance(submit())}>
								<input type="hidden" name="id" value={item.id} />
								<input type="hidden" name="slug" value={item.slug} />
								<button
									class="primary"
									data-confirm="Copy {item.title} to ModKitsu? It gets the address /projects/{item.slug} and stays a draft until you submit its versions."
									data-action="Copy project"
								>
									Copy<span class="visually-hidden"> {item.title}</span>
								</button>
							</form>
						{/if}
					{/snippet}
				</ProjectList>
			{:else if data.projects}
				<EmptyState title="Nothing to copy">
					<p>The Modrinth account you linked owns no public project of a type we have.</p>
				</EmptyState>
			{:else if data.problem?.code !== 'modrinth_not_linked'}
				<Problem problem={data.problem} />
			{:else if data.offered}
				<EmptyState title="Link your Modrinth account first">
					<p>Modrinth then tells us which account is yours, and we show the projects it owns.</p>
					<a class="button primary" href="/settings/accounts">Link Modrinth</a>
				</EmptyState>
			{:else}
				<EmptyState title="Not available here">
					<p>Whoever runs this site has not set up signing in with Modrinth.</p>
				</EmptyState>
			{/if}
		</div>
		<aside class="panel" aria-labelledby="how">
			<h2 id="how">How it works</h2>
			<ul>
				<li>You can copy only what you own at Modrinth, yourself or through an organization.</li>
				<li>Texts, pictures, versions and files come along. Downloads, followers and team do not.</li>
				<li>
					The copy is a draft until you submit its versions. They are scanned and then published, without
					waiting for a review.
				</li>
				<li>Each project is copied once. Later changes at Modrinth do not follow.</li>
			</ul>
			<p>Read the <a href="/legal/content-rules">content rules</a> first.</p>
		</aside>
	</div>

	<Dialog bind:open={choosing} title="Choose another address">
		{#if one && taken}
			<form method="POST" class="stack" {@attach enhance(submit())}>
				<input type="hidden" name="id" value={one.id} />
				<p>{one.title} cannot have the address it has at Modrinth.</p>
				<Field
					label="Address"
					hint="The end of the page's link. Cannot be changed later."
					error={at(taken.problem, ...slugProblems)}
				>
					{#snippet control(attrs)}
						<input
							name="slug"
							minlength="3"
							maxlength="64"
							pattern="[a-z0-9\-]+"
							title="small letters, digits and hyphens"
							required
							autocomplete="off"
							autocapitalize="none"
							spellcheck="false"
							value={taken.slug}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<div class="answers">
					<a class="button" href="/dashboard/modrinth" onclick={(e) => takes(e) && (choosing = false)}>
						Cancel
					</a>
					<button class="primary">Copy project</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	.stack {
		--dialog: 32rem;
	}
	[role='status']:not(:has(*)) {
		position: absolute;
	}
	aside {
		display: grid;
		gap: 0.9rem;
	}
	aside ul {
		display: grid;
		gap: 0.6rem;
		padding-inline-start: 1.25rem;
		list-style: disc;
	}
</style>
