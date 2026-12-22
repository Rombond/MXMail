import { api, expectOk, unwrap } from '$lib/api/client';

class Session {
	/** undefined until the server answered */
	authenticated = $state<boolean>();
	/** signed in by the reverse proxy: no login or logout here */
	sso = $state(false);

	async load() {
		const s = await unwrap(api.GET('/session'));
		this.authenticated = s.authenticated;
		this.sso = s.sso;
	}

	async login(password: string) {
		await expectOk(api.POST('/session', { body: { password } }));
		this.authenticated = true;
	}

	async logout() {
		await expectOk(api.DELETE('/session'));
		this.authenticated = false;
	}
}

export const session = new Session();

// An expired session sends back to the login screen.
api.use({
	onResponse({ response, schemaPath }) {
		if (response.status === 401 && schemaPath !== '/session') session.authenticated = false;
	},
});
