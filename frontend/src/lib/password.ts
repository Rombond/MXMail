const CHARS = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789';

/** Random 20-character password without look-alike characters. */
export function generatePassword(): string {
	let out = '';
	while (out.length < 20) {
		const [b] = crypto.getRandomValues(new Uint8Array(1));
		if (b < CHARS.length * 4) out += CHARS[b % CHARS.length]; // rejection keeps it unbiased
	}
	return out;
}
