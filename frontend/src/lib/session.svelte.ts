import { api, expectOk, unwrap } from '$lib/api/client';

class Session {
	/** undefined until the server answered */
	authenticated = $state<boolean>();

	async load() {
		this.authenticated = (await unwrap(api.GET('/session'))).authenticated;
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
