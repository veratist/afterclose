import { error, redirect } from '@sveltejs/kit';
import { resolveTab, viewOf } from '$lib/views.js';

// Re-runs on param change, so unknown tabs 404 instead of rendering stale.
export function load({ params, url }) {
	if (!viewOf(params.tab)) error(404, `unknown view: ${params.tab}`);
	const to = resolveTab(params.tab);
	if (to !== params.tab) redirect(308, `/view/${to}${url.search}`);
}
