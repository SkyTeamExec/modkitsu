<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { TYPES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let copied = $derived(form && 'copied' in form ? form.copied : undefined);
	let failed = $derived(form && 'problem' in form ? form : undefined);
	const slugProblems = ['invalid_slug', 'slug_taken', 'slug_at_modrinth'];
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
	<div class="split">
		<div class="stack">
			{#if data.projects?.length}
				<ul>
					{#each data.projects as p (p.id)}
						{let mine = $derived(failed?.id === p.id ? failed : undefined)}
						<li class="panel stack">
							<div>
								<h2>{p.title}</h2>
								<p class="muted">{TYPES[p.type].one}</p>
								<p>{p.summary}</p>
							</div>
							{#if p.copied_to}
								<p>Copied. <a href="/dashboard/{p.copied_to}/versions">Open {p.title}</a></p>
							{:else}
								<form method="POST" class="stack" {@attach enhance(submit())}>
									<input type="hidden" name="id" value={p.id} />
									<Field
										label="Address"
										hint="The end of the page's link. Cannot be changed later."
										error={at(mine?.problem, ...slugProblems)}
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
												value={mine?.slug ?? p.slug}
												{...attrs}
											/>
										{/snippet}
									</Field>
									<Problem problem={mine?.problem} fields={slugProblems} />
									<div>
										<button class="primary">Copy<span class="visually-hidden"> {p.title}</span></button>
									</div>
								</form>
							{/if}
						</li>
					{/each}
				</ul>
			{:else if data.projects}
				<EmptyState title="Nothing to copy">
					<p>
						The Modrinth account you linked owns no public project of a type we have. Shaders have no place
						here yet.
					</p>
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
</div>

<style>
	[role='status']:not(:has(*)) {
		position: absolute;
	}
	.split ul {
		display: grid;
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li h2 {
		font-size: 1.125rem;
	}
	aside {
		display: grid;
		gap: 0.9rem;
	}
	aside ul {
		gap: 0.6rem;
		padding-inline-start: 1.25rem;
		list-style: disc;
	}
</style>
