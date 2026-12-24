"""End to end through the admin: a throwaway mailbox and alias, created and deleted at MXRoute too."""
import imaplib, json, secrets, smtplib, time
from common import *
from mxroute import call
U, A, F = (f"mxmail-{n}@{DOMAIN}" for n in ("test", "alias", "forward"))
def check(n, ok, extra=""): print("PASS" if ok else "FAIL", n, "" if ok else extra)
def upstream():
    b, f = (call("GET", f"/domains/{DOMAIN}/{k}") for k in ("email-accounts", "forwarders")); assert b[0] == f[0] == 200
    return {x["username"]: x["quota"] for x in b[1]["data"]}, sorted(x["alias"] for x in f[1]["data"])
def login(pw, up=False):
    try:
        if up: m = imaplib.IMAP4_SSL(UP, 993, ssl_context=ssl.create_default_context(), timeout=15); m.login(U, pw)
        else: m = imap_local(U, pw)
        m.logout(); return True
    except imaplib.IMAP4.error: return False
def send(frm, pw):
    mid = f"<e2e-{time.time_ns()}@{DOMAIN}>"; s = smtp_local(); s.login(U, pw)
    s.sendmail(frm, [A], f"From: {frm}\r\nTo: {A}\r\nSubject: e2e\r\nMessage-ID: {mid}\r\n\r\nhello\r\n"); s.quit(); return mid
adm = Admin(); before = upstream(); assert "mxmail-test" not in before[0] and not {"mxmail-alias", "mxmail-forward"} & set(before[1])
p1, p2 = secrets.token_urlsafe(15), secrets.token_urlsafe(15)
s, d = adm("POST", "/mailboxes", {"address": "x@not-allowed.example", "password": p1, "quotaMb": 50}); check("other domain refused", d == "invalid_address", d)
s, d = adm("POST", "/mailboxes", {"address": ADDR, "password": p1, "quotaMb": 50}); check("existing address refused", d in ("exists", "exists_upstream"), d)
# Filters: a throwaway sender is added then removed; the live settings are only written back unchanged.
filters = lambda: next(f for f in adm("GET", "/filters")[1] if f["domain"] == DOMAIN)
f0, E = filters(), "mxmail-test@example.com"; check("read filters", not f0["error"], f0["error"])
for l in ("allowed", "blocked"):
    s, d = adm("POST", f"/filters/{DOMAIN}/{l}", {"entry": E}); check(f"add to {l}", E in filters()["spam"][l], (s, d))
    s, d = adm("DELETE", f"/filters/{DOMAIN}/{l}/{E}"); check(f"remove from {l}", E not in filters()["spam"][l], (s, d))
s, d = adm("PUT", f"/filters/{DOMAIN}/spam-score", {"score": f0["spam"]["score"]}); check("write spam score", s < 300, (s, d))
s, d = adm("PUT", f"/filters/{DOMAIN}/catch-all", f0["catchAll"]); check("write catch-all", s < 300, (s, d))
check("filters back to their initial state", filters() == f0, filters())
made = alias = fwd = False
try:
    s, d = adm("POST", "/mailboxes", {"address": U, "password": p1, "quotaMb": 50}); made = s < 300; check("create mailbox", made, (s, d))
    check("exists at MXRoute", "mxmail-test" in upstream()[0]); check("local login", login(p1)); check("local password unknown to MXRoute", not login(p1, up=True))
    s, d = adm("POST", "/aliases", {"address": A, "mailbox": U}); alias = s < 300; check("create alias", alias, (s, d)); check("alias at MXRoute", "mxmail-alias" in upstream()[1])
    s, d = adm("DELETE", f"/mailboxes/{U}?upstream=true"); check("delete refused while it has an alias", d == "has_aliases", (s, d))
    dest = lambda: next((f["destinations"] for f in adm("GET", "/aliases")[1]["forwards"] if f["address"] == F), None)
    s, d = adm("POST", "/forwards", {"address": F, "destinations": [U]}); fwd = s < 300; check("create forward", dest() == [U], (s, d))
    s, d = adm("POST", f"/forwards/{F}/alias"); check("forward turned into an alias", s < 300 and dest() is None and "mxmail-forward" in upstream()[1], (s, d))
    if s < 300: adm("DELETE", f"/aliases/{F}"); adm("POST", "/forwards", {"address": F, "destinations": [U]})
    s, d = adm("PUT", f"/forwards/{F}", {"destinations": [U, ADDR]}); check("change forward", sorted(dest() or []) == sorted([U, ADDR]), (s, d))
    try: sent = send(A, p1); check("submission accepted, sending as the alias", True)
    except smtplib.SMTPException as e: sent = None; check("submission accepted, sending as the alias", False, e)
    got = False
    for _ in range(12):
        adm("POST", f"/mailboxes/{U}/sync"); time.sleep(4); m = imap_local(U, p1); got = sent in ids(m, "INBOX") + ids(m, "Junk"); m.logout()
        if got: break
    check("mail to the alias synced to the local mailbox", got)
    s, d = adm("PATCH", f"/mailboxes/{U}", {"password": p2, "quotaMb": 100}); check("change password and quota", s < 300 and login(p2) and not login(p1) and upstream()[0]["mxmail-test"] == 100, (s, d))
    adm("PATCH", f"/mailboxes/{U}", {"active": False}); check("disabled mailbox cannot log in", not login(p2))
    s, d = adm("PATCH", f"/mailboxes/{U}", {"active": True}); check("enable again", login(p2), (s, d))
finally:
    if fwd: s, d = adm("DELETE", f"/forwards/{F}"); check("delete forward", s < 300, (s, d))
    if alias: s, d = adm("DELETE", f"/aliases/{A}"); check("delete alias", s < 300, (s, d))
    if made: s, d = adm("DELETE", f"/mailboxes/{U}?upstream=true"); check("delete mailbox on both sides", s < 300 and not login(p2), (s, d))
    check("MXRoute back to its initial state", upstream() == before, upstream())
