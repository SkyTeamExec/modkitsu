import { expect, test } from 'bun:test';
import { read, type Level } from './console.ts';

test('a line of the console says how bad it is', () => {
	const lines: [string, Level][] = [
		['[Server thread/INFO]: Done (2.1s)!', 'info'],
		["[12:00:00] [Server thread/WARN]: Can't keep up!", 'warn'],
		['[12:00:00 WARN]: [Essentials] Something is old', 'warn'],
		['[12:00:00] [main/ERROR] [net.fabricmc]: Failed', 'error'],
		['java.lang.IllegalStateException: no', 'error'],
		['\tat a.b.C.run(C.java:1)', 'error'],
		['Caused by: java.io.IOException', 'error'],
		['[12:00:01 INFO]: <Kitsu> my [ERROR] is no error', 'info'],
		['   indented after info', ''],
		['Starting net.minecraft.server.Main', ''],
		['[Server thread/WARN]: odd', 'warn'],
		['java.lang.Exception: odd', 'warn'],
		['\tat a.b.C.run(C.java:1)', 'warn'],
		['Loading libraries, please wait...', ''],
		['Exception in thread "main" java.lang.Error', 'error']
	];
	let before: Level = '';
	for (const [line, level] of lines) {
		before = read(line, before).level;
		expect([line, before]).toEqual([line, level]);
	}
	expect(read('[12:00:00 INFO]: Hello', '').tag).toBe('[12:00:00 INFO]:'.length);
});
