// Checks every translation against English: `node locales/check.mjs`. Needs nothing but Node.
// Mistakes fail. Missing texts are only listed, because the app shows them in English.
import { readdirSync, readFileSync } from 'node:fs';

const COMPLETE = ['fr']; // kept up to date by the project: a missing text fails too

const read = (code) => JSON.parse(readFileSync(new URL(`${code}/web.json`, import.meta.url), 'utf8'));
const placeholders = (text) => [...new Set(text.match(/\{\w+\}/g))].sort().join(' ');

const en = read('en');
const keys = Object.keys(en);
let failed = false;

for (const { name: code } of readdirSync(new URL('.', import.meta.url), { withFileTypes: true }).filter((e) => e.isDirectory())) {
	const errors = [];
	let missing = keys;
	try {
		if (Intl.getCanonicalLocales(code)[0] !== code) errors.push(`name the folder ${Intl.getCanonicalLocales(code)[0]}`);
		const texts = read(code);
		missing = keys.filter((key) => !(key in texts));
		for (const [key, text] of Object.entries(texts)) {
			if (!(key in en)) errors.push(`${key}: not in English, remove it`);
			else if (typeof text !== 'string' || !text.trim()) errors.push(`${key}: empty, translate it or remove the line`);
			else if (placeholders(text) !== placeholders(en[key])) errors.push(`${key}: must contain ${placeholders(en[key]) || 'no {placeholder}'}`);
		}
		if (COMPLETE.includes(code)) errors.push(...missing.map((key) => `${key}: missing`));
	} catch (e) {
		errors.push(e.message); // not a language tag, no web.json, or not valid JSON
	}
	console.log(`${code}: ${keys.length - missing.length}/${keys.length} translated`);
	if (!COMPLETE.includes(code)) for (const key of missing) console.log(`  to translate  ${key}: ${JSON.stringify(en[key])}`);
	for (const error of errors) console.error(`  ERROR  ${error}`);
	failed ||= errors.length > 0;
}
process.exit(failed ? 1 : 0);
