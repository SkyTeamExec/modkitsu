// The documentation on the site. The texts are those of the repository: `bun run docs` copies them here,
// as the image of the web app is built from web/ alone, and a test sees that they stay the same.
export const DOCS = {
	'docker-compose': {
		title: 'Run it with Docker Compose',
		group: 'Run your own',
		source: 'deploy/docker/README.md'
	},
	k3s: { title: 'Run it on k3s', group: 'Run your own', source: 'docs/deploy-k3s.md' },
	'sign-in': { title: 'Sign-in providers and email', group: 'Run your own', source: 'docs/sign-in.md' },
	development: { title: 'Develop ModKitsu', group: 'Change it', source: 'docs/development.md' },
	architecture: { title: 'Architecture', group: 'Change it', source: 'docs/architecture.md' },
	launcher: { title: 'The launcher', group: 'Change it', source: 'launcher/README.md' },
	'modpack-format': { title: 'Modpack format', group: 'Build on it', source: 'docs/modpack-format.md' },
	deploy: { title: 'Deploy', group: 'When something goes wrong', source: 'docs/runbooks/deploy.md' },
	rollback: { title: 'Roll back', group: 'When something goes wrong', source: 'docs/runbooks/rollback.md' },
	restore: { title: 'Restore', group: 'When something goes wrong', source: 'docs/runbooks/restore.md' },
	'malicious-file': {
		title: 'A malicious file',
		group: 'When something goes wrong',
		source: 'docs/runbooks/malicious-file.md'
	},
	'dead-letters': {
		title: 'Events that failed',
		group: 'When something goes wrong',
		source: 'docs/runbooks/dead-letters.md'
	},
	secrets: {
		title: 'Change secrets',
		group: 'When something goes wrong',
		source: 'docs/runbooks/secrets-rotation.md'
	}
} as const satisfies Record<string, { title: string; group: string; source: string }>;

export type Doc = keyof typeof DOCS;

const REPOSITORY = 'https://github.com/SkyTeamExec/modkitsu';

/** A link that works from a file in the repository, as one that works on the site. */
function there(from: string, href: string) {
	if (/^([a-z]+:|#|\/)/i.test(href)) return href;
	const { pathname, hash } = new URL(href, `file:///${from}`);
	const path = pathname.slice(1);
	const doc = Object.entries(DOCS).find(([, { source }]) => source === path);
	if (doc) return `/docs/${doc[0]}${hash}`;
	return `${REPOSITORY}/${path.endsWith('/') ? 'tree' : 'blob'}/main/${path}${hash}`;
}

/** The text without its first heading, which is the title of the page, and with links that lead somewhere. */
export const onSite = (source: string, text: string) =>
	text
		.replace(/^# .*\r?\n/, '')
		.replace(/\]\(([^()\s]+)\)/g, (_, href: string) => `](${there(source, href)})`);
