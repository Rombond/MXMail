"""Shared helpers for the prototype tests."""
import imaplib, pathlib, smtplib, ssl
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
