import { expect, test } from 'bun:test';
import { above, actionOf, router } from './routes.ts';

test('an address finds its page, names before parameters', () => {
	const match = router([
		'/dashboard',
		'/dashboard/[slug]',
		'/dashboard/new',
		'/dashboard/[slug]/versions/[id]',
		'/legal/[doc=legal]'
	]);
	expect(match('/dashboard/new')).toEqual({ dir: '/dashboard/new', params: {} });
	expect(match('/dashboard/fox/')).toEqual({ dir: '/dashboard/[slug]', params: { slug: 'fox' } });
	expect(match('/dashboard/fox/versions/1%202')?.params).toEqual({ slug: 'fox', id: '1 2' });
	expect(match('/legal/terms')?.params).toEqual({ doc: 'terms' });
	for (const none of ['/', '/dashboardx', '/dashboard/fox/versions', '/legal/a/b'])
		expect(match(none)).toBeUndefined();
	expect(above('/a/[b]')).toEqual(['', '/a', '/a/[b]']);
});

test('a form names its action', () => {
	const at = (path: string) => actionOf(new URL(path, 'https://modkitsu.my.id'));
	expect(at('/settings?/save')).toBe('save');
	expect(at('/settings?type=mod&/save')).toBe('save');
	expect(at('/settings?type=mod')).toBe('default');
});
