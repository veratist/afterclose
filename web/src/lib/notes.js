// statementkit notes → card lines. pick keeps the lines a card explains,
// drop removes lines a sibling card states (prefix match; a reworded
// upstream line simply reappears).
import { mask } from './privacy.svelte.js';

export const notesOf = (frag, name, pick = [], drop = []) =>
	(frag?.[name]?.notes ?? []).filter(
		(n) => (!pick.length || pick.some((p) => n.startsWith(p))) && !drop.some((d) => n.startsWith(d))
	).map(mask);
