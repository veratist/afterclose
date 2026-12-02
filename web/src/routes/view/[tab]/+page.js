import { error } from '@sveltejs/kit';
import { viewOf } from '$lib/views.js';

// Re-runs on param change, so unknown tabs 404 instead of rendering stale.
export function load({ params }) {
	if (!viewOf(params.tab)) error(404, `unknown view: ${params.tab}`);
}
