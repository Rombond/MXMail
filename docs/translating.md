# Translating MXMail

Each language is one file: `locales/<language>/web.json`. Adding the file is enough, MXMail then offers the language in its menu. No code to change, nothing to install: it can all be done on GitHub.

## Add a language

1. Find the code of your language: `es`, `de`, `it`... Add a region only when it matters, as in `pt-BR`.
2. On GitHub, switch to the `develop` branch, open [`locales/en/web.json`](https://github.com/Rombond/MXMail/blob/develop/locales/en/web.json) and copy its content.
3. In the `locales` folder, choose **Add file > Create new file**, name it `es/web.json` (with your code) and paste.
4. Translate the text on the right of each line. Leave the key on the left as it is.
5. Choose **Propose changes**, then open a pull request to `develop`.

You do not have to translate everything: remove the lines you leave out, and the app shows them in English.

## Fix or complete a language

Open its file on the `develop` branch, click the pencil, and open a pull request to `develop`.

To see what is missing, open the **frontend** check of any recent [CI run](https://github.com/Rombond/MXMail/actions/workflows/ci.yml): it lists the texts to translate for each language.

## Rules

- Keep the words in braces as they are: `{address}`, `{count}`. They are replaced by real values, and can move in the sentence.
- Keep `:blackhole:`, `:fail:` and `*@example.com` as they are: people type them.
- Do not translate names: MXMail, MXRoute, Mailcow, Postfix, IMAP, SMTP, DNS, SPF, DKIM, DMARC.
- Keep it short and plain. Many texts are buttons or column titles.
- Numbers can be 0, 1 or more. Write around plurals, as English does: "Messages collected: {count}".
- Dates, numbers and sizes follow the language by themselves.

The start of a key says where the text shows: `box` is the Mailboxes page, `dash` the home page, `app` the app passwords, `client` the mail app settings, `health` the warnings of the home page.

Error details that come from MXRoute, imapsync or Postfix stay in English. Languages written from right to left are not supported yet: open an issue first.

## Check it on your computer

This needs only Node, and runs on every pull request too:

    node locales/check.mjs

To see the app in your language, follow [Development](development.md).
