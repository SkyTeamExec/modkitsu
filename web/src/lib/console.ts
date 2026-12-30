export type Level = 'error' | 'warn' | 'info' | 'debug' | '';
/** "[12:00:00] [Server thread/WARN]:" of the game, and "[12:00:00 WARN]:" of Paper. */
const TAG =
	/^(?:\[[^\]]*\]:?\s*){0,3}?\[(?:[^\]]*[\s/])?(FATAL|SEVERE|ERROR|WARN(?:ING)?|INFO|DEBUG|TRACE)\](?:\s*\[[^\]]*\])*:?/;
const LEVELS: Record<string, Level> = {
	...{ FATAL: 'error', SEVERE: 'error', ERROR: 'error', WARN: 'warn', WARNING: 'warn' },
	...{ INFO: 'info', DEBUG: 'debug', TRACE: 'debug' }
};
const THROWN = /^(Exception in thread |([\w$]+\.)+[\w$]*(Exception|Error|Throwable)\b)/;

/** How bad a line of a console is and how long the part is that says so. What goes on from the line before,
 *  such as a stack trace, is as bad as that. */
export function read(line: string, before: Level): { level: Level; tag: number } {
	const found = TAG.exec(line);
	if (found) return { level: LEVELS[found[1]!]!, tag: found[0].length };
	const trouble = before === 'warn' || before === 'error';
	if (THROWN.test(line)) return { level: trouble ? before : 'error', tag: 0 };
	return { level: trouble && /^(\s+\S|Caused by: |Suppressed: )/.test(line) ? before : '', tag: 0 };
}
