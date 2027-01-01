import { expect, test } from 'bun:test';
import { check, plain, tail } from './log.ts';

test('what the game writes for launchers becomes lines that people read', () => {
	const time = new Date(1798751204449);
	const at = [time.getHours(), time.getMinutes(), time.getSeconds()]
		.map((n) => String(n).padStart(2, '0'))
		.join(':');
	const log = `before
  <log4j:Event logger="a.B" timestamp="1798751204449" level="WARN" thread="Render thread">
    <log4j:Message><![CDATA[one
two <b> & ]]]]><![CDATA[> c]]></log4j:Message>
    <log4j:Throwable><![CDATA[java.lang.Error: no
	at a.b(C.java:1)
]]></log4j:Throwable>
  </log4j:Event>
<log4j:Event logger="x" timestamp="1798751204449" level="INFO" thread="main &amp; more"><log4j:Message><![CDATA[end]]></log4j:Message></log4j:Event>
after`;
	expect(plain(log).split('\n')).toEqual([
		'before',
		`[${at}] [Render thread/WARN]: one`,
		'two <b> & ]]> c',
		'java.lang.Error: no',
		'\tat a.b(C.java:1)',
		`[${at}] [main & more/INFO]: end`,
		'after'
	]);
	// The start of a log that was cut in the middle of one.
	expect(plain('half a message]]></log4j:Message>\n  </log4j:Event>\nnext')).toBe('half a message\nnext');
	expect(plain('[12:00:00] [main/INFO]: as it is\r\n\r\nend')).toBe(
		'[12:00:00] [main/INFO]: as it is\n\nend'
	);
});

test('a log says what went wrong and what helps', () => {
	const found = (log: string) => check(log).map(({ id }) => id);
	const cases: [string, string, string?][] = [
		['memory', 'java.lang.OutOfMemoryError: Java heap space'],
		['memory', 'Error occurred during initialization of VM\nCould not reserve enough space for object heap'],
		[
			'java',
			'java.lang.UnsupportedClassVersionError: a/B has been compiled by a more recent version of the Java Runtime (class file version 65.0), this version of the Java Runtime only recognizes class file versions up to 61.0',
			'Java 21'
		],
		[
			'missing',
			"\t - Mod 'Iris' (iris) 1.8 requires version 0.6 or later of 'Sodium' (sodium), which is missing!",
			'Sodium'
		],
		[
			'missing',
			"\t - Mod 'Iris' (iris) 1.8.8 requires version 0.6.13 of mod 'Sodium' (sodium), which is missing!",
			'Iris needs Sodium'
		],
		[
			'missing',
			"\t- Mod 'Mod Menu' (modmenu) 13.0.3 requires any version of fabric-api, which is missing!",
			'Mod Menu needs fabric-api'
		],
		[
			'missing',
			"Missing or unsupported mandatory dependencies:\n\tMod ID: 'architectury', Requested by: 'rei', Expected range: '[13,)', Actual version: '[MISSING]'",
			'architectury'
		],
		[
			'missing',
			'- Mod §ejade§r requires §6minecraft§r §o1.21.4 or above§r\n§7Currently, §6minecraft§r§7 is §o1.21.1§r',
			'jade'
		],
		['twice', "Found duplicate mods:\n\tMod ID: 'sodium' from mod files: a.jar, b.jar", 'sodium'],
		['mixin', 'Mixin apply for mod create failed create.mixins.json:A -> b.C', 'create'],
		['mixin', '[main/ERROR]: Mixin apply failed sodium.mixins.json:core.X -> net.y.Z', 'sodium'],
		['graphics', 'GLFW error 65542: WGL: The driver does not appear to support OpenGL'],
		['driver', '# C  [atio6axx.dll+0x1b2f0]', 'atio6axx.dll'],
		['broken', 'java.util.zip.ZipException: zip END header not found'],
		['disk', 'java.io.IOException: There is not enough space on the disk'],
		['session', 'Failed to log in: Invalid session (Try restarting your game)'],
		['port', '**** FAILED TO BIND TO PORT!'],
		['eula', 'You need to agree to the EULA in order to run the server.'],
		['suspect', '\tSuspected Mods: Create (create), Flywheel (flywheel)', 'Create'],
		[
			'side',
			'java.lang.RuntimeException: Attempted to load class net/minecraft/client/gui/Gui for invalid dist DEDICATED_SERVER'
		],
		['loader', 'File mods/x.jar is a Fabric mod and cannot be loaded', 'x.jar']
	];
	for (const [id, log, word] of cases) {
		const [first] = check(`[12:00:00] [main/INFO]: hello\n${log}`);
		expect([log, first?.id]).toEqual([log, id]);
		expect(first!.line).toBeGreaterThan(0);
		if (word) expect(`${first!.title} ${first!.help} ${first!.said}`).toContain(word);
	}
	// Each once, and the last exception only if nothing else says more.
	expect(found('OutOfMemoryError\nx\njava.lang.OutOfMemoryError: a\njava.lang.OutOfMemoryError: b')).toEqual([
		'memory'
	]);
	const thrown =
		'[1] [main/ERROR]: Crash\njava.lang.Error: outer\n\tat a.b(C.java)\nCaused by: java.lang.Exception: inner';
	expect(check(thrown)).toMatchObject([
		{ id: 'thrown', line: 4, said: 'Caused by: java.lang.Exception: inner' }
	]);
	expect(found('[12:00:00] [main/INFO]: Stopping!\n[12:00:00] [main/WARN]: old')).toEqual([]);
	// What players write is no finding.
	expect(found('[12:00:00] [Render thread/INFO]: [CHAT] <Kit> java.lang.OutOfMemoryError: haha')).toEqual([]);
});

test('a mod that is only missing can be looked for by its name', () => {
	const [fabric] = check("Mod 'Iris' (iris) 1.8 requires any version of sodium, which is missing!");
	expect(fabric!.add).toBe('sodium');
	const [forge] = check(
		"Mod ID: 'create', Requested by: 'addon', Expected range: '[6,)', Actual version: '[MISSING]'"
	);
	expect(forge!.add).toBe('create');
	const [old] = check(
		"Mod ID: 'create', Requested by: 'addon', Expected range: '[6,)', Actual version: '5.0'"
	);
	expect(old!.add).toBeUndefined();
});

test('of a long log the end is shared, from the start of a line', () => {
	expect(tail('short\r\nlog')).toBe('short\nlog');
	expect(tail('one\ntwo\nthree', 7)).toBe('three');
});
