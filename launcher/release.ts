// bun launcher/release.ts <built> <out> <tag>: gives the installers their names, and writes launcher.json,
// which tells the site what to offer (web/src/lib/server/launcher.ts) and launchers what is newer.
import { copyFile, mkdir } from 'node:fs/promises';
import { Glob } from 'bun';

const [built, out, tag] = process.argv.slice(2);
if (!built || !out || !/^v\d+\.\d+\.\d+$/.test(tag ?? '')) throw new Error('release.ts <built> <out> <tag>');

const found = [...new Glob('**/*').scanSync(built)];
async function take(end: string, name: string) {
	const [from, ...more] = found.filter((file) => file.endsWith(end));
	if (!from || more.length) throw new Error(`Expected one file *${end}, found ${from ? 1 + more.length : 0}`);
	const file = Bun.file(`${built}/${from}`);
	await copyFile(`${built}/${from}`, `${out}/${name}`);
	const signature = Bun.file(`${built}/${from}.sig`);
	return {
		url: `https://github.com/SkyTeamExec/modkitsu/releases/download/${tag}/${name}`,
		size: file.size,
		sha256: new Bun.CryptoHasher('sha256').update(await file.arrayBuffer()).digest('hex'),
		signature: (await signature.exists()) ? await signature.text() : ''
	};
}

await mkdir(out, { recursive: true });
const files = {
	windows: await take('.exe', 'ModKitsu-Launcher-windows.exe'),
	mac: await take('.dmg', 'ModKitsu-Launcher-mac.dmg'),
	linux: await take('.AppImage', 'ModKitsu-Launcher-linux.AppImage'),
	deb: await take('.deb', 'ModKitsu-Launcher-linux.deb')
};
// Only made when there is a key to sign it with.
const app = found.some((file) => file.endsWith('.app.tar.gz'))
	? await take('.app.tar.gz', 'ModKitsu-Launcher-mac.app.tar.gz')
	: files.mac;
const manifest = {
	version: tag!.slice(1),
	pub_date: new Date().toISOString(),
	platforms: {
		'windows-x86_64': files.windows,
		'linux-x86_64': files.linux,
		'linux-x86_64-deb': files.deb,
		'darwin-x86_64': app,
		'darwin-aarch64': app
	},
	files
};
await Bun.write(`${out}/launcher.json`, JSON.stringify(manifest, null, '\t') + '\n');
