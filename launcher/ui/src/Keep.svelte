<script lang="ts">
	import Collect from '#web/lib/components/Collect.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { stay } from '#web/lib/form.ts';
	import type { Collection } from '#web/lib/shapes.ts';
	import { follow } from '#web/lib/live.ts';
	import { enhance } from './kit/forms.ts';
	import { watch } from './kit/pages.svelte.ts';
	// What the page of a project on the site also offers: to follow it, save it, talk about it or manage it.
	let { slug }: { slug: string } = $props();
	type About = {
		open: boolean;
		following?: boolean;
		collections?: Collection[];
		project: { id: string; member_role?: string };
	};
	let about = $state.raw<About>();
	$effect(() => watch(`/projects/${slug}`, (data) => (about = data as About)));
	let id = $derived(about?.project.id);
	$effect(() => {
		if (id) return follow(`project.${id}`);
	});
	let saving = $state(false);
	let saved = $derived(about?.collections?.some((c) => c.has_project));
</script>

{#if about?.following !== undefined}
	<form method="POST" action="/projects/{slug}/follow" {@attach enhance(stay())}>
		<button name="follow" value={about.following ? '' : '1'} aria-pressed={about.following}>
			<Icon name="heart" filled={about.following} />{about.following ? 'Following' : 'Follow'}
		</button>
	</form>
{/if}
{#if about?.collections}
	<button type="button" onclick={() => (saving = true)}>
		<Icon name="bookmark" filled={saved} />{saved ? 'Saved' : 'Save'}
	</button>
	<div class="narrow">
		<Dialog bind:open={saving} title="Save to a collection">
			<Collect {slug} collections={about.collections} />
		</Dialog>
	</div>
{/if}
{#if about?.open}
	<a class="button" href="/projects/{slug}/comments"><Icon name="people" />Comments</a>
{/if}
{#if about?.project.member_role}
	<a class="button" href="/dashboard/{slug}"><Icon name="settings" />Manage</a>
{/if}

<style>
	.narrow {
		display: contents;
		--dialog: 30rem;
	}
</style>
