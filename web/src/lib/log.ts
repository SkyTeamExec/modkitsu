// What a log of the game says: as lines that people read, and what went wrong in it. The launcher uses it for
// its instances, the site for logs that somebody shares.
import { read, type Level } from './console.ts';

const EVENT = /[ \t]*<log4j:Event ([^>]*)>([\s\S]*?)<\/log4j:Event>[ \t]*(\n?)/g;
const TEXT = /<!\[CDATA\[([\s\S]*?)\]\]>/g;
const NAMED: Record<string, string> = { lt: '<', gt: '>', amp: '&', quot: '"', apos: "'" };

/** Newer versions of the game write XML for launchers. This makes of it what stands in latest.log. */
export function plain(log: string): string {
	const clock = (time: string) => {
		const at = new Date(Number(time));
		return [at.getHours(), at.getMinutes(), at.getSeconds()].map((n) => String(n).padStart(2, '0')).join(':');
	};
	return (
		log
			.replaceAll('\r\n', '\n')
			// The end of a long log may begin within one.
			.replace(/^((?:(?!<log4j:Event )[\s\S])*?)\]\]><\/log4j:Message>\s*<\/log4j:Event>/, '$1')
			.replace(EVENT, (_, about: string, inside: string, end: string) => {
				const said = (name: string) =>
					(new RegExp(`\\b${name}="([^"]*)"`).exec(about)?.[1] ?? '').replace(
						/&(\w+);/g,
						(whole, name: string) => NAMED[name] ?? whole
					);
				// Each of its parts, the message and what was thrown, may be split where it has a "]]>" itself.
				const parts = [...inside.matchAll(/<log4j:(?:Message|Throwable)>([\s\S]*?)<\/log4j:/g)].map(
					([, part]) => [...part!.matchAll(TEXT)].map(([, text]) => text).join('')
				);
				const text = parts.map((part) => part.replace(/\n+$/, '')).join('\n');
				return `[${clock(said('timestamp'))}] [${said('thread')}/${said('level')}]: ${text}${end}`;
			})
	);
}

/** What one upload takes: the web server refuses a form of more than 512 KiB. */
export const LOG_MOST = 400_000;

/** The end of a log that is too long to share, from the start of a line. */
export function tail(log: string, most = LOG_MOST): string {
	const text = log.replaceAll('\r\n', '\n');
	if (text.length <= most) return text;
	const cut = text.slice(-most);
	return cut.slice(cut.indexOf('\n') + 1);
}

export type Line = { n: number; text: string; level: Level; tag: number };
/** The lines, each with how bad it is. */
export function lines(log: string): Line[] {
	let level: Level = '';
	return log.split('\n').map((text, i) => {
		const seen = read(text, level);
		level = seen.level;
		return { n: i + 1, text, ...seen };
	});
}

export type Finding = {
	id: string;
	title: string;
	help: string;
	/** Where it stands, counted from 1, and what stands there. */
	line: number;
	said: string;
	/** A mod that is not there at all, to look for. */
	add?: string;
};
type Known = [
	id: string,
	found: RegExp,
	title: string | ((m: RegExpExecArray) => string),
	help: string | ((m: RegExpExecArray) => string)
];

/** Java 8 writes class files of version 52, and each Java one more. */
const javaOf = (version: string) => Number(version) - 44;
/** What can go wrong, the cause before what follows from it. One line of a log is read at a time. */
const KNOWN: Known[] = [
	[
		'memory',
		/OutOfMemoryError|Could not reserve enough space/,
		'The game ran out of memory',
		'Give it more memory in the options of the instance, but not more than half of what the computer has.'
	],
	[
		'java',
		/UnsupportedClassVersionError(?:.*?class file version (\d+))?/,
		'Something needs a newer Java',
		(m) =>
			`${m[1] ? `It is made for Java ${javaOf(m[1])}. ` : ''}Clear “Your own Java” in the options of the instance if one is set. Otherwise take a build of the mod for this version of Minecraft.`
	],
	[
		'missing',
		/Mod '([^']+)'.* requires .* of (?:mod )?'?([^',]+?)'?(?: \([\w-]+\))?, which is missing/,
		(m) => `${m[1]} needs ${m[2]}`,
		(m) => `Add ${m[2]} to the instance, in a version for this Minecraft and this loader.`
	],
	[
		'missing',
		/Mod ID: '([^']+)', Requested by: '([^']+)', Expected range: '([^']+)', Actual version: '([^']+)'/,
		(m) => `${m[2]} needs ${m[1]}`,
		(m) =>
			m[4] === '[MISSING]'
				? `Add ${m[1]} ${m[3]} to the instance.`
				: `${m[1]} is there as ${m[4]}, but it has to be ${m[3]}. Update both.`
	],
	[
		'missing',
		/Mod (?:§.)*([\w-]+)(?:§.)* requires (?:§.)*([\w-]+)(?:§.)* (.+)/,
		(m) => `${m[1]} needs ${m[2]}`,
		(m) => `It asks for ${m[2]} ${m[3]!.replace(/§./g, '')}. Take another version of ${m[1]} or of ${m[2]}.`
	],
	[
		'missing',
		/Mod '([^']+)'.* (?:requires|is incompatible with|breaks|conflicts with) (.+)/,
		(m) => `${m[1]} does not fit to another mod`,
		(m) => `It says: ${m[2]} Update both, or switch one of them off.`
	],
	[
		'twice',
		/Mod ID: '([^']+)' from mod files: (.+)|(?:DuplicateModsFoundException|Found duplicate mods)/,
		(m) => (m[1] ? `${m[1]} is there twice` : 'A mod is there twice'),
		(m) => (m[2] ? `Remove all but one of these: ${m[2]}` : 'Remove one of the two files.')
	],
	[
		'loader',
		/(?:File |Mod File:? ?)?(\S+\.jar)\S* is (?:a|for) (Fabric|Forge|NeoForge|Quilt|LiteLoader)\b/i,
		(m) => `${m[1]!.split(/[\\/]/).pop()} is for another loader`,
		(m) => `It is made for ${m[2]}. Take its build for the loader of this instance.`
	],
	[
		'mixin',
		/Mixin apply (?:for mod )?(?:failed )?([\w-]+)(?: failed)?[. ]/,
		(m) => `${m[1]} cannot change the game as it wants`,
		(m) =>
			`${m[1]} is made for another version of Minecraft or of another mod, or two mods want the same place. Update it, or switch it off to see if the game starts.`
	],
	[
		'graphics',
		/GLFW error 65542|Pixel format not accelerated|does not (?:appear to )?support OpenGL/,
		'The graphics driver has no OpenGL that the game can use',
		'Install the newest driver from the maker of your graphics card, not the one that Windows brings.'
	],
	[
		'driver',
		/# C\s+\[((?:nvoglv|ig\w*icd|atio?\w*xx|amdvlk|libGL|libnvidia|i965|iris)[\w.-]*)/i,
		(m) => `The graphics driver crashed (${m[1]})`,
		'Update the driver. If it stays, switch off shaders and mods that change how the game draws.'
	],
	[
		'broken',
		/zip END header not found|invalid LOC header|error in opening zip file|Invalid or corrupt jarfile/,
		'A file is broken',
		'Choose “Check and repair files” in the menu of the instance. If it is a mod of your own, download it again.'
	],
	[
		'disk',
		/No space left on device|not enough space on the disk/,
		'The disk is full',
		'Free some gigabytes and start the game again.'
	],
	[
		'side',
		/for invalid dist DEDICATED_SERVER|Environment type SERVER/,
		'A mod that is only for players is on the server',
		'Remove it from the server. Players can keep it.'
	],
	[
		'port',
		/FAILED TO BIND TO PORT/,
		'Another program has the port of the server',
		'Stop the other server, or give this one another port.'
	],
	[
		'eula',
		/You need to agree to the EULA/,
		'The EULA of Minecraft is not accepted',
		'Read it, and set eula=true in eula.txt if you agree.'
	],
	[
		'session',
		/Invalid session/,
		'The server did not accept your sign-in',
		'Close the game and start it again. If it stays, sign in to Microsoft again under Settings.'
	],
	[
		'suspect',
		/Suspected Mods?: (?!NONE)(.+)/,
		(m) => `The crash report suspects ${m[1]!.split(', ')[0]!.replace(/ \([\w-]+\).*/, '')}`,
		(m) => `Update it, or switch it off to see if the game starts. It names: ${m[1]}`
	]
];
/** The name of the mod that a line says is not there. */
const missing = (line: string) =>
	/ of (?:mod )?'?([^',]+?)'?(?: \([\w-]+\))?, which is missing/.exec(line)?.[1] ??
	/Mod ID: '([^']+)',.*Actual version: '\[MISSING\]'/.exec(line)?.[1];
const THROWN = /^(?:Caused by: )?(?:[\w$]+\.)+[\w$]*(?:Exception|Error)\b/;

/** What went wrong and what helps, each once. Empty if there is nothing that this knows. */
export function check(log: string): Finding[] {
	const found: Finding[] = [];
	let thrown: Finding | undefined;
	for (const { n, text, level } of lines(log)) {
		// Players can write anything.
		if (text.includes('[CHAT]') || /^\S+ \[Server thread\/INFO\]: </.test(text)) continue;
		for (const [id, pattern, title, help] of KNOWN) {
			const m = pattern.exec(text);
			if (!m) continue;
			const say = (words: typeof title) => (typeof words === 'string' ? words : words(m));
			const one: Finding = { id, title: say(title), help: say(help), line: n, said: text.trim() };
			const add = id === 'missing' ? missing(text) : undefined;
			if (add) one.add = add;
			// Fabric and Forge say some of it twice, in general and by name.
			const known = found.findIndex(
				(f) => f.id === id && (f.title === one.title || f.title === 'A mod is there twice')
			);
			if (known < 0) found.push(one);
			else if (found[known]!.title !== one.title) found[known] = one;
			break;
		}
		if (level === 'error' && THROWN.test(text))
			thrown = {
				id: 'thrown',
				title: 'There is an error that ModKitsu does not know',
				help: 'Share the log with whoever makes the mod that is named in it, or with somebody who helps you.',
				line: n,
				said: text.trim()
			};
	}
	return found.length || !thrown ? found.slice(0, 20) : [thrown];
}
