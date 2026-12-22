// Tiny typed i18n runtime. Catalogs are the JSON files in `locales/`; English defines the keys.
import en from '../../../../locales/en/web.json';
import fr from '../../../../locales/fr/web.json';

export type Key = keyof typeof en;
export type Locale = 'en' | 'fr';
const catalogs: Record<Locale, Partial<Record<Key, string>>> = { en, fr };
export const LOCALES: { code: Locale; name: string }[] = [
	{ code: 'en', name: 'English' },
	{ code: 'fr', name: 'Français' },
];
const STORAGE_KEY = 'mxmail-lang';

const supported = (tag: string | null | undefined): Locale | undefined =>
	LOCALES.find((l) => l.code === tag?.slice(0, 2).toLowerCase())?.code;

class I18n {
	locale = $state<Locale>('en');

	init() {
		let saved: string | null = null;
		try {
			saved = localStorage.getItem(STORAGE_KEY);
		} catch {
			/* private mode */
		}
		this.apply(supported(saved) ?? navigator.languages.map(supported).find(Boolean) ?? 'en');
	}

	set(locale: Locale) {
		try {
			localStorage.setItem(STORAGE_KEY, locale);
		} catch {
			/* ignore */
		}
		this.apply(locale);
	}

	private apply(locale: Locale) {
		this.locale = locale;
		document.documentElement.lang = locale;
	}
}

export const i18n = new I18n();

/** Translate a key and fill its `{name}` placeholders. */
export function t(key: Key, params: Record<string, string | number> = {}): string {
	const msg = catalogs[i18n.locale][key] ?? en[key] ?? key;
	return msg.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
}

export const hasKey = (key: string): key is Key => key in en;

/** Date and time from unix seconds. */
export const dateTime = (unix: number) =>
	new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' }).format(unix * 1000);

export const number = (n: number) => new Intl.NumberFormat(i18n.locale).format(n);

/** Short day from an ISO date (2026-12-22). */
export const day = (iso: string) => new Intl.DateTimeFormat(i18n.locale, { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(new Date(iso));

/** Size from a number of megabytes. */
export const size = (mb: number) => {
	const [value, unit] = mb >= 1024 ? [mb / 1024, 'gigabyte'] : [mb, 'megabyte'];
	return new Intl.NumberFormat(i18n.locale, { style: 'unit', unit, maximumFractionDigits: 1 }).format(value);
};
