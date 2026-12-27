import { expect, test } from 'bun:test';
import { parse } from './launcher.ts';

test('only whole releases of our own are offered', () => {
	const file = (at: string) => ({ url: `https://${at}`, size: 5, sha256: 'ab' });
	const ours = 'github.com/SkyTeamExec/modkitsu/releases/download/v1.2.3/a.exe';
	const release = parse({
		version: '1.2.3',
		files: { windows: file(ours), mac: file('evil.example/a.dmg'), amiga: file(ours) }
	});
	expect(release).toEqual({ version: '1.2.3', files: { windows: file(ours) } });
	for (const bad of [null, {}, { version: '1.2.3' }, { version: '<b>', files: { windows: file(ours) } }])
		expect(parse(bad)).toBeNull();
});
