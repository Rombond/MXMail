"""Create, modify and delete a throwaway mailbox and alias at MXRoute."""
import imaplib, secrets, ssl, time
from common import DOMAIN, UP
from mxroute import call
D, U, A = f"/domains/{DOMAIN}", "mxmail-test", "mxmail-alias"
BOX, FWD = D + "/email-accounts", D + "/forwarders"
def check(n, ok, extra=""): print("PASS" if ok else "FAIL", n, extra)
def boxes(): s, d = call("GET", BOX); assert s == 200, (s, d); return {x["username"]: (x["quota"], x["limit"]) for x in d["data"]}
def fwds(): s, d = call("GET", FWD); assert s == 200, (s, d); return d["data"]
def login(pw, tries=5):
    for _ in range(tries):
        try:
            m = imaplib.IMAP4_SSL(UP, 993, ssl_context=ssl.create_default_context(), timeout=15)
            m.login(f"{U}@{DOMAIN}", pw); m.logout(); return True
        except imaplib.IMAP4.error: time.sleep(1)
    return False
pw = lambda: secrets.token_urlsafe(18) + "aA1"
for bad in ("/domains/not-allowed.example/email-accounts", "/domains"):
    try: call("POST", bad, {}); check("guard " + bad, False)
    except PermissionError: check("guard blocks " + bad, True)
b0, f0 = boxes(), fwds()
assert U not in b0 and A not in str(f0), "test names already exist, stop"
p1, p2 = pw(), pw(); made = alias = False
try:
    s, d = call("POST", BOX, {"username": U, "password": p1, "quota": 50, "limit": 10}); made = s == 201
    check("create mailbox", made, (s, d))
    if made:
        check("IMAP login", login(p1))
        s, d = call("POST", BOX, {"username": U, "password": p1, "quota": 50, "limit": 10}); check("duplicate refused", s >= 400, (s, d))
        s, d = call("PATCH", f"{BOX}/{U}", {"quota": 100}); check("change quota", s == 200 and boxes()[U][0] == 100, (s, d))
        s, d = call("PATCH", f"{BOX}/{U}", {"password": p2}); check("change password", s == 200 and login(p2), (s, d))
        check("old password refused", not login(p1, 1))
        s, d = call("POST", FWD, {"alias": A, "destinations": [f"{U}@{DOMAIN}"]}); alias = s in (200, 201)
        check("create alias", alias and A in str(fwds()), (s, d))
finally:
    if alias: s, d = call("DELETE", f"{FWD}/{A}"); check("delete alias", s in (200, 204), (s, d))
    if made: s, d = call("DELETE", f"{BOX}/{U}"); check("delete mailbox", s in (200, 204), (s, d))
    check("mailboxes and aliases back to initial state", boxes() == b0 and fwds() == f0)
