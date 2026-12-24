<script lang="ts">
	import './layout.css';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { onMount } from 'svelte';
	import MailIcon from '@lucide/svelte/icons/mail';
	import SettingsIcon from '@lucide/svelte/icons/settings-2';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import Login from '$lib/components/login.svelte';
	import Toaster from '$lib/components/ui/toaster/toaster.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Menu from '$lib/components/ui/dropdown-menu';
	import { errorText } from '$lib/api/client';
	import { i18n, LOCALES, t, type Locale } from '$lib/i18n/index.svelte';
	import { session } from '$lib/session.svelte';
	import { theme } from '$lib/theme.svelte';
	import { toast } from '$lib/toast.svelte';

	let { children } = $props();

	const links = [
		{ href: '/', label: 'nav.dashboard' },
		{ href: '/mailboxes', label: 'nav.mailboxes' },
		{ href: '/aliases', label: 'nav.aliases' },
		{ href: '/filters', label: 'nav.filters' },
		{ href: '/sync', label: 'nav.sync' },
		{ href: '/dns', label: 'nav.dns' },
	] as const;

	onMount(() => {
		i18n.init();
		theme.init();
		session.load().catch((e) => toast.error(errorText(e)));
	});

	const logout = () => session.logout().catch((e) => toast.error(errorText(e)));
</script>

{#if session.authenticated === false}
	<Login />
{:else if session.authenticated}
	<header class="border-b">
		<div class="flex h-14 items-center gap-1 px-4 md:px-6">
			<span class="mr-3 hidden items-center sm:flex gap-2 font-semibold"><MailIcon class="size-5" />MXMail</span>
			<nav class="flex min-w-0 flex-1 overflow-x-auto sm:gap-1">
				{#each links as l (l.href)}
					<a
						href={resolve(l.href)}
						aria-current={page.url.pathname === l.href ? 'page' : undefined}
						class="shrink-0 rounded-md px-2 sm:px-2.5 py-1.5 text-sm text-muted-foreground hover:text-foreground aria-[current=page]:bg-accent aria-[current=page]:text-foreground"
					>
						{t(l.label)}
					</a>
				{/each}
			</nav>
			<Menu.Root>
				<Menu.Trigger>
					{#snippet child({ props })}
						<Button {...props} variant="ghost" size="icon" aria-label={t('nav.settings')}><SettingsIcon /></Button>
					{/snippet}
				</Menu.Trigger>
				<Menu.Content align="end" class="w-40">
					<Menu.RadioGroup value={theme.value} onValueChange={(v) => theme.set(v as typeof theme.value)}>
						<Menu.RadioItem value="light">{t('theme.light')}</Menu.RadioItem>
						<Menu.RadioItem value="dark">{t('theme.dark')}</Menu.RadioItem>
						<Menu.RadioItem value="system">{t('theme.system')}</Menu.RadioItem>
					</Menu.RadioGroup>
					<Menu.Separator />
					<Menu.RadioGroup value={i18n.locale} onValueChange={(v) => i18n.set(v as Locale)}>
						{#each LOCALES as l (l.code)}<Menu.RadioItem value={l.code}>{l.name}</Menu.RadioItem>{/each}
					</Menu.RadioGroup>
				</Menu.Content>
			</Menu.Root>
			{#if !session.sso}<Button variant="ghost" size="icon" aria-label={t('nav.logout')} onclick={logout}><LogOutIcon /></Button>{/if}
		</div>
	</header>
	<main class="px-4 py-6 md:px-6">{@render children()}</main>
{/if}
<Toaster />
