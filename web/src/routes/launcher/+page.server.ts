import { newestLauncher } from '#lib/server/launcher.ts';

export async function load(event) {
	const agent = event.request.headers.get('user-agent') ?? '';
	const system = /Android|iPhone|iPad/.test(agent)
		? ''
		: /Windows/.test(agent)
			? 'windows'
			: /Mac OS X/.test(agent)
				? 'mac'
				: /Linux/.test(agent)
					? 'linux'
					: '';
	return { release: await newestLauncher(event), system };
}
