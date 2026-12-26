import { expect, type Page } from '@playwright/test';
import { createHash } from 'node:crypto';
import { rename, writeFile } from 'node:fs/promises';
import {
	agree,
	clean,
	createProject,
	inspectBoth,
	main,
	moderator,
	open,
	person,
	signIn,
	submitVersion,
	test,
	unique
} from './helpers.ts';

/** Reloads the inbox until the message is there: it travels through events. */
async function arrives(page: Page, message: string) {
	await expect(async () => {
		await open(page, '/notifications');
		await expect(main(page).getByRole('link', { name: message })).toBeVisible({ timeout: 1000 });
	}).toPass({ intervals: [1000], timeout: 60_000 });
}

test('follow, comment, warn and forget', async ({ browser, page }, info) => {
	test.setTimeout(600_000);
	const id = unique();
	const [slug, title] = [`news-${id}`, `News ${id}`];
	const shot = (on: Page, name: string) => inspectBoth(on, info, `${name}-${info.project.name}`);
	const maker = page;
	const mod = await moderator(browser, `judge${id}`);

	/** Submits a version and lets the moderator pass it. */
	async function release(number: string, file: Buffer) {
		await submitVersion(maker, slug, number, file);
		await expect(async () => {
			await open(mod, '/moderation');
			await mod.getByRole('link', { name: title }).click({ timeout: 2000 });
		}).toPass({ intervals: [2000], timeout: 90_000 });
		await mod.getByLabel('Reason').fill('Looks fine');
		await mod.getByRole('button', { name: 'Approve and publish' }).click();
		await expect(mod).toHaveURL('/moderation');
		await expect(async () => {
			await maker.reload();
			await expect(main(maker).getByText('Published').first()).toBeVisible({ timeout: 1000 });
		}).toPass({ intervals: [1000], timeout: 60_000 });
	}

	await signIn(maker, `news${id}`);
	await createProject(maker, slug, title);
	await release('1.0.0', clean());
	await open(maker, `/dashboard/${slug}`);
	await maker.getByRole('button', { name: 'Make the project public' }).click();
	await expect(maker.getByText('The project is public')).toBeVisible();

	// Two readers: one wants to hear about new versions, one has turned that off.
	const fan = await person(browser, `fan${id}`, `/projects/${slug}`);
	await fan.getByRole('button', { name: 'Follow', exact: true }).click();
	await expect(fan.getByRole('button', { name: 'Unfollow' })).toBeVisible();
	await shot(fan, 'project-followed');
	const quiet = await person(browser, `quiet${id}`, `/projects/${slug}`);
	await quiet.getByRole('button', { name: 'Follow', exact: true }).click();
	await expect(quiet.getByRole('button', { name: 'Unfollow' })).toBeVisible();
	await open(quiet, '/settings/notifications');
	await quiet.getByRole('switch', { name: 'Inbox: New versions of projects you follow' }).uncheck();
	await quiet.getByRole('button', { name: 'Save preferences' }).click();
	await expect(quiet.getByText('Preferences saved')).toBeVisible();
	await shot(quiet, 'settings-notifications');

	// A new version reaches the follower who wants it, and nobody else.
	const second = clean();
	await release('2.0.0', second);
	await arrives(fan, `${title} 2.0.0 is out`);
	await expect(fan.getByRole('link', { name: /Inbox.*1 unread/ })).toBeVisible();
	await shot(fan, 'notifications');
	await fan.getByRole('button', { name: 'Mark all as read' }).click();
	await expect(fan.getByRole('button', { name: 'Mark all as read' })).toHaveCount(0);
	await open(quiet, '/notifications');
	await expect(quiet.getByRole('heading', { name: 'Nothing yet' })).toBeVisible();

	// A comment is told to the team.
	await open(fan, `/projects/${slug}/comments`);
	await fan.getByLabel('Your comment').fill('Works **great** <script>alert(1)</script>');
	await fan.getByRole('button', { name: 'Post comment' }).click();
	await expect(fan.getByRole('article').getByText('great')).toBeVisible();
	await shot(fan, 'comments');
	await arrives(maker, `New comment on ${title}`);

	// The follower joins the team, by invitation.
	await open(maker, `/dashboard/${slug}/team`);
	await maker.getByLabel('User name').fill(`fan${id}`);
	await maker.getByRole('button', { name: 'Send invitation' }).click();
	await expect(maker.getByText('Invited', { exact: true })).toBeVisible();
	await open(fan, '/dashboard');
	await fan.getByRole('button', { name: `Accept ${title}` }).click();
	await expect(main(fan).getByRole('heading', { name: title }).getByRole('link')).toBeVisible();

	// A published file turns out to be malicious: who downloaded it signed in is told.
	await open(fan, `/projects/${slug}/download`);
	const downloaded = fan.waitForEvent('download');
	await fan.getByRole('main').getByRole('link', { name: 'Download test.jar' }).click();
	await downloaded;
	// web.sh watches for this file, then does what an operator who learns of malware does:
	// blocks the hash and has the scanner look at every file again.
	const sha = createHash('sha512').update(second).digest('hex');
	await writeFile(`e2e/.taint-${id}.tmp`, sha);
	await rename(`e2e/.taint-${id}.tmp`, `e2e/.taint-${id}`);
	await arrives(
		fan,
		`Malicious file found in ${title} 2.0.0. You downloaded it: delete the file and check your computer.`
	);

	// Deleting the account takes the comment and the membership with it.
	await open(fan, '/settings');
	await fan.getByLabel('Write your user name to confirm').fill(`fan${id}`);
	await fan.getByRole('button', { name: 'Delete account' }).click();
	await agree(fan, 'Delete account');
	await expect(fan.getByText('Account deleted')).toBeVisible();
	await expect(async () => {
		await open(maker, `/projects/${slug}/comments`);
		await expect(maker.getByText('Nobody has commented yet.')).toBeVisible({ timeout: 1000 });
		await open(maker, `/dashboard/${slug}/team`);
		await expect(maker.getByRole('cell', { name: `fan${id}` })).toHaveCount(0, { timeout: 1000 });
		await expect(maker.getByRole('row')).toHaveCount(2, { timeout: 1000 });
	}).toPass({ intervals: [1000], timeout: 60_000 });

	// Somebody else leaves a team on their own.
	await open(maker, `/dashboard/${slug}/team`);
	await maker.getByLabel('User name').fill(`quiet${id}`);
	await maker.getByRole('button', { name: 'Send invitation' }).click();
	await expect(maker.getByText('Invited', { exact: true })).toBeVisible();
	await open(quiet, '/dashboard');
	await quiet.getByRole('button', { name: `Accept ${title}` }).click();
	await open(quiet, `/dashboard/${slug}`);
	await quiet.getByRole('button', { name: 'Leave team' }).click();
	await agree(quiet, 'Leave team');
	await expect(quiet).toHaveURL('/dashboard');
	await expect(main(quiet).getByRole('heading', { name: title })).toHaveCount(0);
});
