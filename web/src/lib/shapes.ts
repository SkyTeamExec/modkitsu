import type { components } from '#lib/api/schema.d.ts';
import type { ProjectType } from '#lib/content.ts';

// What shared components show. Apart from lib/server, because the launcher has those components too, but no
// server.
type Project = components['schemas']['project'];
export type Tag = components['schemas']['tag'];
export type Collection = components['schemas']['collection'];
/** The addresses of one picture in two formats. */
export type Picture = { avif: string; webp: string };
/** A project in a list. */
export type Card = Pick<Project, 'id' | 'slug' | 'title' | 'summary' | 'downloads' | 'updated_at'> & {
	type: ProjectType;
	loaders: string[];
	categories: string[];
	picture: Picture | null;
	by?: { name: string; href: string };
	visibility?: Project['visibility'];
	followers?: number;
	scene: Picture | null;
};
