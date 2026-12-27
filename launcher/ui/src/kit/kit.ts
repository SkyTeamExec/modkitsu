// What the pages of web/ need of @sveltejs/kit, which is not here.
import type { Component, Snippet } from 'svelte';

export class HttpError {
	constructor(
		readonly status: number,
		readonly message: string
	) {}
}
export class Redirect {
	constructor(
		readonly status: number,
		readonly location: string
	) {}
}
export class Failure<T = unknown> {
	constructor(
		readonly status: number,
		readonly data: T
	) {}
}
export function error(status: number, message = ''): never {
	throw new HttpError(status, message);
}
export function redirect(status: number, location: string): never {
	throw new Redirect(status, location);
}
export const fail = <T>(status: number, data: T) => new Failure(status, data);

export type Cookies = {
	get: (name: string) => string | undefined;
	set: (name: string, value: string, options: object) => void;
};
export type Data = Record<string, unknown>;
export type RequestEvent = {
	url: URL;
	params: Record<string, string>;
	/** Only what they ask of one: no form is sent anywhere before an action reads it. */
	request: Request;
	cookies: Cookies;
	// eslint-disable-next-line @typescript-eslint/no-explicit-any -- lib/server/session.ts keeps an answer there
	locals: any;
	getClientAddress: () => string;
	setHeaders: (headers: Record<string, string>) => void;
	parent: () => Promise<Data>;
};
export type Action = (event: RequestEvent) => unknown;
/** One file of web/src/routes. */
export type File = {
	default?: Component<{ data: Data; form?: unknown; params: Record<string, string>; children?: Snippet }>;
	load?: (event: RequestEvent) => Data | void | Promise<Data | void>;
	actions?: Record<string, Action>;
};
