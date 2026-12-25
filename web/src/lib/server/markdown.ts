import { Marked } from 'marked';
import sanitizeHtml from 'sanitize-html';

const marked = new Marked({
	gfm: true,
	async: false,
	renderer: {
		// Images become links below, and links do not nest: here only the text is kept.
		link({ href, tokens }) {
			const text = tokens.map((t) =>
				t.type === 'image' ? { type: 'text' as const, raw: t.raw, text: t.text || 'Image' } : t
			);
			return `<a href="${href.replaceAll('&', '&amp;').replaceAll('"', '&quot;')}">${this.parser.parseInline(text)}</a>`;
		}
	}
});

/** Markdown written by anyone, as HTML that is safe to put in a page. */
export function markdown(source: string): string {
	try {
		return render(source);
	} catch (cause) {
		// Thousands of nested quotes overflow the parser's stack. The page must still open.
		console.error('markdown not rendered', cause instanceof Error ? cause.name : cause);
		return `<p>${source.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')}</p>`;
	}
}

function render(source: string): string {
	const html = sanitizeHtml(marked.parse(source) as string, {
		allowedTags: [
			...['h2', 'h3', 'h4', 'h5', 'h6', 'p', 'br', 'hr', 'blockquote', 'ul', 'ol', 'li', 'pre', 'code'],
			...['strong', 'em', 'b', 'i', 'del', 's', 'sub', 'sup', 'kbd', 'a', 'details', 'summary'],
			...['table', 'thead', 'tbody', 'tr', 'th', 'td']
		],
		allowedAttributes: { a: ['href', 'rel'], ol: ['start'], td: ['align'], th: ['align'] },
		allowedSchemes: ['http', 'https', 'mailto'],
		allowProtocolRelative: false,
		transformTags: {
			// The page itself has the h1.
			...Object.fromEntries([1, 2, 3, 4, 5].map((n) => [`h${n}`, `h${n + 1}`])),
			a: (tagName, { href }) => ({
				tagName,
				attribs: { ...(href && { href }), rel: 'nofollow ugc noopener noreferrer' }
			}),
			// An image elsewhere would tell its host who reads this page: link to it.
			img: (_, { src, alt }) => ({
				tagName: 'a',
				attribs: { href: src ?? '', rel: 'nofollow ugc noopener noreferrer' },
				text: alt || 'Image'
			})
		}
	});
	// Wide tables scroll on their own, also with the keyboard. Text is escaped by now, so these are
	// real tags, and the sanitizer has balanced them.
	return html
		.replaceAll('<table>', '<div class="wide" role="group" aria-label="Table" tabindex="0"><table>')
		.replaceAll('</table>', '</table></div>');
}
