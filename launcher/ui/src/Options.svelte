<script lang="ts">
	import { untrack } from 'svelte';
	import Drop from '#web/lib/components/Drop.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance } from './api.ts';
	import Confirm from './Confirm.svelte';
	import Face from './Face.svelte';
	import { act, app, keep } from './state.svelte.ts';
	import VersionFields from './VersionFields.svelte';
	import { what } from './words.ts';
	let { instance }: { instance: Instance } = $props();
	// A form begins with what is, and is the person's from then on.
	const first = untrack(() => $state.snapshot(instance));
	const id = first.id;

	let name = $state(first.name);
	let memory = $state<number | null>(first.memory);
	let javaArgs = $state(first.java_args);
	let java = $state(first.java ?? '');
	let width = $state<number | null>(first.size?.[0] ?? null);
	let height = $state<number | null>(first.size?.[1] ?? null);
	let usual = $derived(instance.loader === 'vanilla' ? 2048 : 4096);

	let group = $state(first.group);
	let groups = $derived([...new Set((app.instances ?? []).map((i) => i.group).filter(Boolean))].sort());
	let gamemode = $state(first.gamemode);
	let mangohud = $state(first.mangohud);
	let picture = $state(first.picture);
	let input = $state<HTMLInputElement>()!;
	const SIDE = 160;
	const choose = (file?: File) =>
		act('picture', async () => {
			input.value = '';
			if (!file) return;
			const whole = await createImageBitmap(file).catch(() => {
				throw 'This file is no picture that can be shown. Take a PNG, JPEG or WebP.';
			});
			// Its middle, small: it is kept with the options and read each time.
			const side = Math.min(whole.width, whole.height);
			const canvas = Object.assign(document.createElement('canvas'), { width: SIDE, height: SIDE });
			const brush = canvas.getContext('2d')!;
			brush.imageSmoothingEnabled = side > SIDE;
			brush.imageSmoothingQuality = 'high';
			const [x, y] = [(whole.width - side) / 2, (whole.height - side) / 2];
			brush.drawImage(whole, x, y, side, side, 0, 0, SIDE, SIDE);
			picture = canvas.toDataURL('image/png');
		});

	const save = (e: SubmitEvent) => {
		e.preventDefault();
		act('options', async () => {
			const size: [number, number] | null = width && height ? [width, height] : null;
			keep(
				await api.change({
					id,
					options: {
						...{ name, memory, java_args: javaArgs, java: java.trim() || null, size, picture },
						...{ group, gamemode, mangohud }
					}
				})
			);
			toast('Options saved');
		});
	};

	let game = $state(first.game);
	let loader = $state(first.loader);
	let build = $state(first.build);
	let ready = $state(false);
	let asking = $state(false);
	let other = $derived(game !== instance.game || loader !== instance.loader || build !== instance.build);
	let on = $derived(id in app.games);
	let others = $derived((app.instances ?? []).filter((i) => i.id !== id));
	let from = $state('');
	let source = $derived(others.find((i) => i.id === from) ?? others[0]);
	let copying = $state(false);
	const copyKeys = () =>
		act('keys', async () => {
			const count = await api.copyKeys({ id, from: source!.id });
			toast(`${count} keys are the same as in ${source!.name} now`);
		});
	const move = () =>
		act(`install ${id}`, async () => {
			keep(await api.moveTo({ id, game, loader, build }));
			build = null;
			toast(`This is ${what({ game, loader })} now`);
		});
</script>

<Drop
	title="Drop to use as its picture"
	about="A PNG, JPEG, WebP or GIF"
	ends={['.png', '.jpg', '.jpeg', '.webp', '.gif']}
	take={([file]) => choose(file)}
/>
<form class="panel stack" onsubmit={save}>
	<div class="look" role="group" aria-label="Picture">
		<Face src={picture || first.icon} size="big" own />
		<div>
			<div class="row">
				<button type="button" onclick={() => input.click()}><Icon name="upload" />Choose a picture</button>
				{#if picture}<button type="button" class="quiet danger" onclick={() => (picture = '')}>
						Remove
					</button>{/if}
			</div>
			<p class="muted">Only you see it. It stays on this computer, also when you export the instance.</p>
		</div>
		<input
			class="visually-hidden"
			type="file"
			accept="image/png,image/jpeg,image/webp,image/gif"
			tabindex="-1"
			aria-label="Picture"
			bind:this={input}
			onchange={() => choose(input.files?.[0])}
		/>
	</div>
	<Field label="Name">
		{#snippet control(own)}<input bind:value={name} maxlength="80" required {...own} />{/snippet}
	</Field>
	<Field label="Group" hint="Instances of one group stand together on Home. Empty for none.">
		{#snippet control(own)}
			<input bind:value={group} maxlength="40" list="groups" {...own} />
			<datalist id="groups">
				{#each groups as one (one)}<option value={one}></option>{/each}
			</datalist>
		{/snippet}
	</Field>
	<Field
		label="Memory in MB"
		hint="Empty for {usual}. More than half of what your computer has makes everything slower."
	>
		{#snippet control(own)}
			<input type="number" bind:value={memory} min="512" max="65536" placeholder={String(usual)} {...own} />
		{/snippet}
	</Field>
	<div class="pair">
		<Field label="Width of the window">
			{#snippet control(own)}
				<input type="number" bind:value={width} min="320" max="16384" placeholder="854" {...own} />
			{/snippet}
		</Field>
		<Field label="Height of the window">
			{#snippet control(own)}
				<input type="number" bind:value={height} min="240" max="16384" placeholder="480" {...own} />
			{/snippet}
		</Field>
	</div>
	{#if app.os === 'linux'}
		<fieldset>
			<legend>While playing</legend>
			<label class="row">
				<input type="checkbox" role="switch" bind:checked={gamemode} />Use GameMode, if it is installed
			</label>
			<label class="row">
				<input type="checkbox" role="switch" bind:checked={mangohud} />Show MangoHud, if it is installed
			</label>
		</fieldset>
	{/if}
	<details>
		<summary>Java</summary>
		<div class="stack">
			<Field label="Arguments for Java" hint="Only if somebody you trust told you what to write here.">
				{#snippet control(own)}<input bind:value={javaArgs} spellcheck="false" {...own} />{/snippet}
			</Field>
			<Field
				label="Your own Java"
				hint="The full path of java. Empty for the one Mojang made for this version."
			>
				{#snippet control(own)}<input bind:value={java} spellcheck="false" {...own} />{/snippet}
			</Field>
		</div>
	</details>
	<div><button class="primary" disabled={app.busy.options}>Save options</button></div>
</form>

{#if source}
	<section class="panel stack">
		<div>
			<h2>Keys</h2>
			<p class="muted">Use the keys that you chose in another instance, also those of its mods.</p>
		</div>
		<div class="keys" onchange={(e) => (from = (e.target as HTMLSelectElement).value)}>
			<Select
				name="from"
				label="Copy the keys of"
				value={source.id}
				options={others.map((i) => ({
					value: i.id,
					label: i.name === what(i) ? i.name : `${i.name} (${what(i)})`
				}))}
			/>
			<button type="button" disabled={on || app.busy.keys} onclick={() => (copying = true)}>
				<Icon name="copy" />Copy keys
			</button>
		</div>
		{#if on}<p class="muted">Close the game first: it writes down its own keys when it ends.</p>{/if}
	</section>
	<Confirm bind:open={copying} title="Copy the keys of {source.name}?" yes="Copy keys" onyes={copyKeys}>
		<p>
			The keys of {instance.name} are replaced by them. Other settings stay, and so do the keys of mods that only
			{instance.name} has.
		</p>
	</Confirm>
{/if}

<section class="panel stack">
	<h2>Version and loader</h2>
	<VersionFields bind:game bind:loader bind:build bind:ready />
	<div>
		<button
			type="button"
			disabled={!ready || !other || on || app.busy[`install ${id}`]}
			onclick={() => (asking = true)}
		>
			Change to {what({ game, loader })}
		</button>
	</div>
</section>

<Confirm bind:open={asking} title="Change to {what({ game, loader })}?" yes="Change" onyes={move}>
	{#if game !== instance.game}
		<p>Your worlds are copied first: Minecraft cannot take a world back to an older version.</p>
	{/if}
	{#if instance.items.some((i) => i.kind === 'mod')}
		<p>
			Mods that were made for {what(instance)} can stop the game from starting. Update them afterwards on the Content
			tab.
		</p>
	{/if}
	{#if game === instance.game}<p>Worlds and settings stay as they are.</p>{/if}
</Confirm>

<style>
	.look {
		display: flex;
		align-items: center;
		gap: 1.25rem;
	}
	.look > div {
		display: grid;
		gap: 0.4rem;
		min-width: 0;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
		gap: 1rem;
	}
	.keys {
		display: grid;
		grid-template-columns: minmax(0, 24rem) auto;
		justify-content: start;
		align-items: end;
		gap: 0.75rem;
	}
	summary {
		width: fit-content;
		font-weight: 500;
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	details .stack {
		padding-top: 1rem;
	}
</style>
