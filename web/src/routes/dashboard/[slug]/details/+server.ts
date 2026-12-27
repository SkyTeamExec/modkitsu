import { redirect } from '@sveltejs/kit';

/** Where the details were before they became the first page of a project. */
export const GET = ({ params }) => redirect(308, `/dashboard/${params.slug}`);
