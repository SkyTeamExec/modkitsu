<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Danger from '#lib/components/Danger.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let profile = $derived(form && 'values' in form && form.values ? form : undefined);
	let problem = $derived(form && 'confirm' in form ? form.confirm : undefined);
	let shown = $derived(data.account.display_name || data.account.username);
	let pictureForm: HTMLFormElement;

	/** Sends the middle square, made small here: photos are far larger than what is kept. */
	async function onchange(e: Event & { currentTarget: HTMLInputElement }) {
		const input = e.currentTarget;
		const [file] = input.files ?? [];
		if (!file) return;
		try {
			const image = await createImageBitmap(file);
			const side = Math.min(image.width, image.height);
			const canvas = document.createElement('canvas');
			canvas.width = canvas.height = Math.min(256, side);
			const at = [(image.width - side) / 2, (image.height - side) / 2] as const;
			canvas.getContext('2d')!.drawImage(image, ...at, side, side, 0, 0, canvas.width, canvas.height);
			const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
			const small = new DataTransfer();
			small.items.add(new File([blob!], 'picture.png', { type: 'image/png' }));
			input.files = small.files;
		} catch {
			// Not a picture this browser can read: the server says what is wrong with it.
		}
		pictureForm.requestSubmit();
	}
</script>

<Head title="Account settings" />

<section class="panel setting">
	<div class="about">
		<h2>Profile</h2>
		<p>How others see you, on your page, your projects and your comments.</p>
	</div>
	<div class="stack">
		{#if data.welcome}
			<Notice>
				<p>
					<strong>Welcome to ModKitsu.</strong> Your provider gave us no public name, so choose how others see you
					here.
				</p>
			</Notice>
		{/if}
		<div class="picture">
			<Avatar name={shown} src={data.account.avatar_url} size="big" />
			<div class="stack">
				<form
					method="POST"
					action="?/picture"
					enctype="multipart/form-data"
					bind:this={pictureForm}
					{@attach enhance(submit('Picture saved'))}
				>
					<div class="button choose">
						<Icon name="upload" />Choose a picture
						<input
							type="file"
							name="picture"
							accept="image/png,image/jpeg,image/gif"
							aria-label="Choose a picture"
							required
							{onchange}
						/>
					</div>
					<button class="no-js">Save picture</button>
				</form>
				{#if data.account.avatar_url}
					<form method="POST" action="?/unpicture" {@attach enhance(submit('Picture removed'))}>
						<button class="quiet" data-confirm="Remove your picture?" data-action="Remove">
							<Icon name="trash" />Remove picture
						</button>
					</form>
				{/if}
				<p class="muted">PNG, JPEG or GIF. The middle square is kept.</p>
			</div>
		</div>
		<Problem problem={form && 'picture' in form ? form.picture : undefined} />
		<form method="POST" action="?/profile" class="stack" {@attach enhance(submit('Profile saved'))}>
			<input type="hidden" name="next" value={data.next} />
			<div class="names">
				<Field
					label="User name"
					hint={data.account.rename_after
						? `Nobody else can have it. You can take another one from ${formatDate(data.account.rename_after)} on, or go back to your old one now.`
						: 'Your nickname and the address of your profile. Nobody else can have it, also not with other capitals. You can change it once a week, and its capitals at any time.'}
					error={at(profile?.problem, 'invalid_username', 'username_taken', 'renamed_recently')}
				>
					{#snippet control(attrs)}
						<input
							name="username"
							required
							minlength="2"
							maxlength="32"
							autocomplete="username"
							autocapitalize="none"
							spellcheck="false"
							value={profile?.values.username ?? data.account.username}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<Field
					label="Display name"
					hint="Shown instead of the user name. May stay empty."
					error={at(profile?.problem, 'invalid_display_name')}
				>
					{#snippet control(attrs)}
						<input
							name="display_name"
							maxlength="64"
							autocomplete="nickname"
							value={profile?.values.display_name ?? data.account.display_name}
							{...attrs}
						/>
					{/snippet}
				</Field>
			</div>
			<Problem
				problem={profile?.problem}
				fields={['invalid_username', 'username_taken', 'renamed_recently', 'invalid_display_name']}
			/>
			<div class="row">
				<button class="primary">Save profile</button>
			</div>
		</form>
	</div>
</section>

<section class="panel setting">
	<div class="about">
		<h2>Your data</h2>
		<p>
			A JSON file with what your account holds: profile, skins, sign-in providers, sessions and API tokens.
		</p>
	</div>
	<p>
		<a class="button" href="/v1/me/export" data-sveltekit-reload>
			<Icon name="download" />Download your data
		</a>
	</p>
</section>

<Danger
	title="Delete account"
	lead="This cannot be undone."
	points={[
		'You are signed out everywhere, and your names, skins, sign-in providers, two-factor key and API tokens are removed.',
		'An open withdrawal is cancelled, and what is left in your balance can no longer be withdrawn.',
		'Your projects stay online. Make somebody else an owner first if they should be looked after.'
	]}
>
	<form method="POST" action="?/delete" class="stack" {@attach enhance(submit('Account deleted'))}>
		<Field label="Write your user name to confirm" error={at(problem, 'invalid_confirm')}>
			{#snippet control(attrs)}
				<input name="confirm" autocomplete="off" autocapitalize="none" required {...attrs} />
			{/snippet}
		</Field>
		<Problem {problem} fields={['invalid_confirm']} />
		<div>
			<button class="destroy" data-confirm="Delete your account for good?" data-action="Delete account">
				<Icon name="trash" />Delete account
			</button>
		</div>
	</form>
</Danger>

<style>
	.picture {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1.25rem;
	}
	.picture .stack {
		flex: 1 1 12rem;
		gap: 0.5rem;
		justify-items: start;
	}
	.names {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
		gap: 1.25rem;
	}
	.choose {
		position: relative;
		overflow: hidden;
	}
	.choose input {
		position: absolute;
		inset: 0;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	.choose:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
</style>
