import { Marked } from 'marked';
import sanitizeHtml, { type Tag } from 'sanitize-html';

const marked = new Marked({
	gfm: true,
	async: false,
	renderer: {
		// Images can become links below, and links do not nest: here only the text of such an image is
		// kept.
		link({ href, tokens }) {
			const text = tokens.map((t) =>
				t.type === 'image' ? { type: 'text' as const, raw: t.raw, text: t.text || 'Image' } : t
			);
			return `<a href="${href.replaceAll('&', '&amp;').replaceAll('"', '&quot;')}">${this.parser.parseInline(text)}</a>`;
		}
	}
});

/** For pages that show images: a link around one keeps it. */
const pictured = new Marked({ gfm: true, async: false });

/**
 * Markdown written by anyone, as HTML that is safe to put in a page. An image elsewhere would tell its
 * host who reads the page: it is shown from the address `show` gives for it, or else becomes a link.
 */
export function markdown(source: string, show?: (url: string) => string | null): string {
	try {
		return render(source, show);
	} catch (cause) {
		// Thousands of nested quotes overflow the parser's stack. The page must still open.
		console.error('markdown not rendered', cause instanceof Error ? cause.name : cause);
		return `<p>${source.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')}</p>`;
	}
}

function render(source: string, show?: (url: string) => string | null): string {
	const html = sanitizeHtml((show ? pictured : marked).parse(source) as string, {
		allowedTags: [
			...['h2', 'h3', 'h4', 'h5', 'h6', 'p', 'br', 'hr', 'blockquote', 'ul', 'ol', 'li', 'pre', 'code'],
			...['strong', 'em', 'b', 'i', 'del', 's', 'sub', 'sup', 'kbd', 'a', 'details', 'summary'],
			...['table', 'thead', 'tbody', 'tr', 'th', 'td', 'div', 'center', 'img']
		],
		allowedAttributes: {
			...{ a: ['href', 'rel'], ol: ['start'], img: ['src', 'alt', 'width', 'height', 'loading', 'decoding'] },
			...Object.fromEntries(['p', 'div', 'h2', 'h3', 'h4', 'td', 'th'].map((tag) => [tag, ['align']]))
		},
		allowedSchemes: ['http', 'https', 'mailto'],
		allowProtocolRelative: false,
		transformTags: {
			// The page itself has the h1.
			...Object.fromEntries([1, 2, 3, 4, 5].map((n) => [`h${n}`, `h${n + 1}`])),
			a: (tagName, { href }) => ({
				tagName,
				attribs: { ...(href && { href }), rel: 'nofollow ugc noopener noreferrer' }
			}),
			iframe: (_, { src = '' }): Tag => {
				const film = /^(?:https?:)?\/\/(?:www\.)?youtube(?:-nocookie)?\.com\/embed\/([\w-]+)/.exec(src)?.[1];
				if (!film) return { tagName: 'iframe', attribs: {} };
				return {
					tagName: 'a',
					attribs: {
						href: `https://www.youtube.com/watch?v=${film}`,
						rel: 'nofollow ugc noopener noreferrer'
					},
					text: 'Watch the video'
				};
			},
			img: (_, { src = '', alt = '', width = '', height = '' }): Tag => {
				const shown = show && URL.canParse(src) && src.startsWith('https://') && show(src);
				if (!shown)
					return {
						tagName: 'a',
						attribs: { href: src, rel: 'nofollow ugc noopener noreferrer' },
						text: alt || 'Image'
					};
				const size = /^\d{1,4}%?$/;
				return {
					tagName: 'img',
					attribs: {
						...{ src: shown, alt },
						...(size.test(width) && { width }),
						...(size.test(height) && { height }),
						...{ loading: 'lazy', decoding: 'async' }
					}
				};
			}
		}
	});
	// Wide tables scroll on their own, also with the keyboard. Text is escaped by now, so these are
	// real tags, and the sanitizer has balanced them.
	return html
		.replaceAll('<table>', '<div class="wide" role="group" aria-label="Table" tabindex="0"><table>')
		.replaceAll('</table>', '</table></div>');
}
