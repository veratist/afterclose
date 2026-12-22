// Search-box grammar shared by Table (local filter), rows.js (server wire)
// and store/rows.go (mirror: parseQ, colText, foldMatch). Terms are
// whitespace-separated; "..." quotes a term or value, \" and \\ escape.
//
//   AAPL            bare term: folded substring anywhere in the row's
//                   non-masked columns (bare terms AND together)
//   class:"Stocks"  column term: the column's displayed cell text equals
//                   the value (folded, commas stripped); repeated terms for
//                   one column OR, different columns AND
//   class:(blank)   matches missing/null/empty cells (via "(blank)")
//
// resolve(name) maps a column name to its key; null keeps the token as bare
// text, as typed — the box survives card-to-card navigation.

export const foldQ = (s) => String(s).toLowerCase().replaceAll(',', '');

export function parseQ(text, resolve = (s) => s) {
	const bare = [];
	const cols = new Map();
	const s = String(text ?? '');
	const n = s.length;
	let i = 0;
	const quoted = () => {
		let out = '';
		let j = i + 1;
		while (j < n && s[j] !== '"') {
			if (s[j] === '\\' && j + 1 < n) {
				out += s[j + 1];
				j += 2;
			} else out += s[j++];
		}
		i = j < n ? j + 1 : n;
		return out;
	};
	const stop = (re) => {
		const st = i;
		while (i < n && !re.test(s[i])) i++;
		return s.slice(st, i);
	};
	while (i < n) {
		while (i < n && /\s/.test(s[i])) i++;
		if (i >= n) break;
		let key;
		let qkey = false;
		if (s[i] === '"') {
			key = quoted();
			qkey = true;
		} else key = stop(/[\s":]/);
		if (s[i] === ':') {
			i++;
			const val = s[i] === '"' ? quoted() : stop(/\s/);
			if (!val) continue;
			const col = resolve(key);
			if (col == null) bare.push(`${key}:${val}`);
			else {
				if (!cols.has(col)) cols.set(col, []);
				if (!cols.get(col).includes(val)) cols.get(col).push(val);
			}
		} else if (key) bare.push(key);
	}
	return { bare, cols };
}

// formatQ serializes a parsed predicate back to box text: column terms
// carry nameOf(key) (display labels for the box, keys for the server wire).
export function formatQ({ bare = [], cols = new Map() }, nameOf = (k) => k) {
	const word = (s) => (/^[^\s:"\\]+$/.test(s) ? s : `"${String(s).replaceAll('\\', '\\\\').replaceAll('"', '\\"')}"`);
	const out = bare.map(word);
	for (const [k, vals] of cols) for (const v of vals) out.push(`${word(nameOf(k))}:${word(v)}`);
	return out.join(' ');
}
