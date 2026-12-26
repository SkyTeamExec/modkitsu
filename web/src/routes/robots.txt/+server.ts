// Pages that must stay out of search results say so themselves, which a crawler can only read if it
// may open them. What is listed here has nothing to read.
export const GET = ({ url }) =>
	new Response(
		`User-agent: *\nDisallow: /v1/\nDisallow: /admin/\nDisallow: /dashboard\nDisallow: /moderation\nDisallow: /settings\n\nSitemap: ${url.origin}/sitemap.xml\n`,
		{ headers: { 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'public, max-age=3600' } }
	);
