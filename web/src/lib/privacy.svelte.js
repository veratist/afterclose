// Privacy mode: account numbers print as asterisks everywhere they show.
// The eye button in $lib/Controls.svelte toggles it; the mode persists.
import { account } from './account.svelte.js';

export const privacy = $state({ on: false });
try {
	privacy.on = localStorage.getItem('afterclose.privacy') === '1';
} catch {}

export function togglePrivacy() {
	privacy.on = !privacy.on;
	try {
		if (privacy.on) localStorage.setItem('afterclose.privacy', '1');
		else localStorage.removeItem('afterclose.privacy');
	} catch {}
}

// mask asterisks every account number inside s. Known ids replace as
// substrings (longest first, so a member id's tail never survives inside its
// prefix, e.g. U123 under U123-P), which also catches file names and notes
// that embed them; a bare letter-led id shape (U63921102, AAA0000001) masks
// too, so cells print masked before the account list has loaded. Plain
// dates pass through. The privacy.on and account.known reads track the
// render, so a toggle or a late-arriving account list repaints masked values.
export function mask(s) {
	if (!privacy.on) return s == null ? '' : String(s);
	let out = String(s);
	for (const id of [...account.known].sort((a, b) => b.length - a.length))
		out = out.replaceAll(id, '*'.repeat(id.length));
	return out.replace(/(?<![A-Za-z0-9])[A-Za-z][A-Za-z0-9]*\d{5,}/g, (t) =>
		t.replace(/[A-Za-z0-9]/g, '*')
	);
}
