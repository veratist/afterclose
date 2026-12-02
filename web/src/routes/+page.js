import { redirect } from '@sveltejs/kit';

// Data is the landing destination: uploads and the import ledger.
export function load() {
	redirect(307, '/data');
}
