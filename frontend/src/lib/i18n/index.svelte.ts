// Tiny typed i18n runtime. Each `locales/<language tag>/web.json` is a language: adding the file is enough.
// English defines the keys and fills the gaps of the others, which are only downloaded when chosen.
import en from '../../../../locales/en/web.json';

export type Key = keyof typeof en;
type Catalog = Partial<Record<Key, string>>;

const files = import.meta.glob<Catalog>(['../../../../locales/*/web.json', '!../../../../locales/en/web.json'], { import: 'default' });
const loaders = new Map(Object.entries(files).map(([path, load]) => [path.split('/').at(-2)!, load]));

/** A language in its own words: "Français", "Português (Brasil)". */
function nameOf(code: string): string {
	const name = new Intl.DisplayNames([code], { type: 'language' }).of(code) ?? code;
	return name.charAt(0).toLocaleUpperCase(code) + name.slice(1);
}

export const LOCALES = ['en', ...loaders.keys()].map((code) => ({ code, name: nameOf(code) })).sort((a, b) => a.name.localeCompare(b.name));
const STORAGE_KEY = 'mxmail-lang';

/** The closest language we have: the same tag, else the same language from another region. */
function supported(tag: string | null): string | undefined {
	if (!tag) return;
	const wanted = tag.toLowerCase();
	const base = wanted.split('-')[0];
	const codes = LOCALES.map((l) => l.code);
	return codes.find((c) => c.toLowerCase() === wanted) ?? codes.find((c) => c === base) ?? codes.find((c) => c.split('-')[0] === base);
}

class I18n {
	locale = $state('en');
	catalog = $state.raw<Catalog>(en);

	/** The saved language, else the browser's. Runs before the first render. */
	async init() {
		let saved: string | null = null;
		try {
			saved = localStorage.getItem(STORAGE_KEY);
		} catch {
			/* private mode */
		}
		const locale = supported(saved) ?? navigator.languages.map(supported).find(Boolean) ?? 'en';
		await this.apply(locale).catch(() => {}); // English is better than no page
	}

	async set(locale: string) {
		await this.apply(locale);
		try {
			localStorage.setItem(STORAGE_KEY, locale);
		} catch {
			/* ignore */
		}
	}

	private async apply(locale: string) {
		this.catalog = (await loaders.get(locale)?.()) ?? en;
		this.locale = locale;
		document.documentElement.lang = locale;
	}
}

export const i18n = new I18n();

/** Translate a key and fill its `{name}` placeholders. */
export function t(key: Key, params: Record<string, string | number> = {}): string {
	const msg = i18n.catalog[key] ?? en[key] ?? key;
	return msg.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
}

export const hasKey = (key: string): key is Key => key in en;

/** Date and time from unix seconds. */
export const dateTime = (unix: number) =>
	new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' }).format(unix * 1000);

export const number = (n: number) => new Intl.NumberFormat(i18n.locale).format(n);

/** Short day from an ISO date (2026-12-22). */
export const day = (iso: string) => new Intl.DateTimeFormat(i18n.locale, { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(new Date(iso));

const withUnit = (value: number, unit: string) => new Intl.NumberFormat(i18n.locale, { style: 'unit', unit, maximumFractionDigits: 1 }).format(value);

export const seconds = (n: number) => withUnit(n, 'second');

/** Size from a number of megabytes. */
export const size = (mb: number) => (mb >= 1024 ? withUnit(mb / 1024, 'gigabyte') : withUnit(mb, 'megabyte'));
