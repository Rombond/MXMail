"""Shared helpers for the prototype tests."""
import imaplib, json, pathlib, smtplib, ssl, urllib.error, urllib.request
ROOT = pathlib.Path(__file__).resolve().parent.parent
ENV = dict(l.split("=", 1) for l in (ROOT / ".env").read_text().splitlines() if "=" in l and not l.startswith("#"))
ADDR, UP = ENV["TEST_ADDRESS"], ENV["MX_HOST"]
DOMAIN = ADDR.split("@")[1]
secret = lambda n: (ROOT / "state" / n).read_text().strip()
local_tls = ssl.create_default_context(cafile=str(ROOT / "state/tls/cert.pem"))

def imap_local(user=ADDR, pw=None):
    m = imaplib.IMAP4_SSL("localhost", 1993, ssl_context=local_tls, timeout=20)
    m.login(user, pw or secret("local-pass")); return m

def imap_up():
    m = imaplib.IMAP4_SSL(UP, 993, ssl_context=ssl.create_default_context(), timeout=20)
    m.login(ADDR, secret("upstream-pass")); return m

def smtp_local():
    s = smtplib.SMTP("localhost", 1587, timeout=20)
    s.starttls(context=local_tls); return s

def ids(m, box):
    """Message-IDs in a folder, duplicates kept."""
    if m.select(f'"{box}"', readonly=True)[0] != "OK": return []
    n = m.search(None, "ALL")[1][0].split()
    if not n: return []
    d = m.fetch(b",".join(n), "(BODY.PEEK[HEADER.FIELDS (MESSAGE-ID)])")[1]
    return [x[1].decode().split(":", 1)[1].strip() for x in d if isinstance(x, tuple)]

class Admin:
    """Logged-in client of the admin API."""
    def __init__(self):
        self.cookie = None
        s, _, h = self.raw("POST", "/session", {"password": secret("admin-pass")})
        assert s < 300, s
        self.cookie = h["Set-Cookie"].split(";")[0]

    def raw(self, method, path, body=None):
        r = urllib.request.Request("http://127.0.0.1:8085/api/v1" + path, method=method,
            data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"})
        if self.cookie: r.add_header("Cookie", self.cookie)
        try:
            with urllib.request.urlopen(r, timeout=90) as f: s, raw, h = f.status, f.read(), f.headers
        except urllib.error.HTTPError as e: s, raw, h = e.code, e.read(), e.headers
        return s, json.loads(raw) if raw else None, h

    def __call__(self, method, path, body=None):
        s, d, _ = self.raw(method, path, body)
        code = next((e.get("value") for e in (d or {}).get("errors", []) if e.get("location") == "code"), None) if s >= 400 else None
        return s, code or d

    def ensure_test_mailbox(self):
        """Import the test mailbox once, with the password in state/local-pass."""
        s, d = self("GET", "/mailboxes"); assert s == 200, d
        if ADDR not in [m["address"] for m in d["mailboxes"]]:
            s, d = self("POST", "/mailbox-imports", {"address": ADDR, "upstreamPassword": secret("upstream-pass"), "password": secret("local-pass")})
            assert s < 300, (s, d)
