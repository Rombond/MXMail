"""Instant sync, app passwords, sync pause, and the Mailcow import/copy commands.

A second, throwaway Dovecot plays the part of Mailcow. Everything created here is deleted at the end."""
import imaplib, json, secrets, smtplib, sqlite3, subprocess, time
from common import *
from mxroute import call
U = f"mxmail-test@{DOMAIN}"; SRC = "mxmail-source"
def check(n, ok, extra=""): print("PASS" if ok else "FAIL", n, "" if ok else extra)
def login(user, pw):
    try: imap_local(user, pw).logout(); return True
    except imaplib.IMAP4.error: return False
def smtp_login(user, pw):
    s = smtp_local()
    try: s.login(user, pw); return True
    except smtplib.SMTPException: return False
    finally: s.close()
def drop(m, box, mid): return m.append(box, None, None, f"From: {ADDR}\r\nMessage-ID: {mid}\r\nSubject: test\r\n\r\nhello\r\n".encode())
def newid(): return f"<mig-{time.time_ns()}@{DOMAIN}>"
def wait(f, sec):
    t = time.time()
    while time.time() - t < sec:
        if f(): return time.time() - t
        time.sleep(0.5)
def local_ids(box="INBOX", user=ADDR):
    m = imap_local(user + "*sync", secret("master-pass")); r = ids(m, box); m.logout(); return r
def box(a): return next(b for b in adm("GET", "/mailboxes")[1]["mailboxes"] if b["address"] == a)
def cli(*a, data): return subprocess.run(["docker", "compose", "exec", "-T", "mxmail", "mxmail", *a], cwd=ROOT, input=json.dumps(data), capture_output=True, text=True, timeout=60)
adm = Admin(); adm.ensure_test_mailbox()

# instant sync: only IMAP IDLE can explain a few seconds, the full sync runs every 5 min
check("watch is live", wait(lambda: box(ADDR)["watching"], 25) is not None)
up = imap_up()
for i in range(2):
    mid = newid(); drop(up, "INBOX", mid); took = wait(lambda: mid in local_ids(), 25)
    check(f"new mail collected by itself in {took and round(took, 1)} s", took is not None)

# app passwords
path = f"/mailboxes/{ADDR}/app-passwords"
s, d = adm("POST", path, {"name": "test-app"}); app = d["password"]; i = next(x["id"] for x in adm("GET", path)[1] if x["name"] == "test-app")
check("app password: IMAP and SMTP", login(ADDR, app) and smtp_login(ADDR, app)); check("main password still works", login(ADDR, secret("local-pass")))
check("hostile username refused", not login("x' OR 1=1 --", app))
adm("DELETE", f"{path}/{i}"); check("deleted app password refused", not login(ADDR, app))

# pause
adm("PATCH", f"/mailboxes/{ADDR}", {"sync": False}); check("watch stops when paused", wait(lambda: not box(ADDR)["watching"], 25) is not None)
mid = newid(); drop(up, "INBOX", mid); adm("POST", "/sync"); time.sleep(6)
check("paused: mail stays at MXRoute", mid in ids(up, "INBOX") and mid not in local_ids()); check("manual sync refused", adm("POST", f"/mailboxes/{ADDR}/sync")[1] == "paused")
adm("PATCH", f"/mailboxes/{ADDR}", {"sync": True}); check("resumed: mail collected", wait(lambda: mid in local_ids(), 30) is not None); up.logout()

# import and copy
pw = secrets.token_urlsafe(15); h = subprocess.run(["docker", "compose", "exec", "-T", "dovecot", "doveadm", "pw", "-s", "BLF-CRYPT", "-p", pw], cwd=ROOT, capture_output=True, text=True).stdout.strip()
assert U.split("@")[0] not in [x["username"] for x in call("GET", f"/domains/{DOMAIN}/email-accounts")[1]["data"]]
try:
    exp = {"masterUser": "sync", "masterPassword": secret("master-pass"), "mailboxes": [{"address": U, "hash": h, "upstreamPassword": ""}]}
    r = cli("import-mailcow", U, data=exp); check("not created at MXRoute without -create", r.returncode == 1 and "use -create" in r.stdout, r)
    r = cli("import-mailcow", "-create", U, data=exp); check("-create: made on both sides, old password works", r.returncode == 0 and login(U, pw), r)
    db = sqlite3.connect(f"file:{ROOT}/state/db/mail.db?mode=ro", uri=True); exp["mailboxes"][0]["upstreamPassword"] = db.execute("SELECT upstream_password FROM mailbox WHERE address=?", (U,)).fetchone()[0]; db.close()
    adm("DELETE", f"/mailboxes/{U}")
    r = cli("import-mailcow", U, data=exp); check("import keeps the password and starts paused", r.returncode == 0 and login(U, pw) and not box(U)["sync"], r)
    subprocess.run(["docker", "run", "-d", "--rm", "--name", SRC, "--network", "mxmail_default", "-p", "127.0.0.1:2993:993", "-v", f"{ROOT}/state/db:/data:ro", "-v", f"{ROOT}/state/tls:/tls:ro",
        "-v", f"{ROOT}/state/master-users:/etc/dovecot/master-users:ro", "mxmail-dovecot"], check=True, capture_output=True); time.sleep(2)
    src = imaplib.IMAP4_SSL("localhost", 2993, ssl_context=local_tls, timeout=20); src.login(U + "*sync", secret("master-pass"))
    src.create("Projets"); a, b, c = newid(), newid(), newid(); drop(src, "INBOX", a); drop(src, "INBOX", b); drop(src, "Projets", c)
    old = set(local_ids("Projets", U))  # files of an earlier run: deleting a mailbox keeps them
    r = cli("copy-mailcow", "-host", SRC, U, data=exp); check("copy: all folders", {a, b} <= set(local_ids(user=U)) and [x for x in local_ids("Projets", U) if x not in old] == [c], r)
    check("copy: source untouched", len(ids(src, "INBOX")) == 2)
    r = cli("copy-mailcow", "-host", SRC, U, data=exp); check("second copy adds nothing", local_ids(user=U).count(a) == 1 and "0 messages" in r.stdout, r)
    src.select("INBOX"); src.store("1", "+FLAGS", r"\Deleted"); src.expunge()
    r = cli("copy-mailcow", "-mirror", "-host", SRC, U, data=exp); check("-mirror follows deletions", local_ids(user=U) == [b], r)
    adm("PATCH", f"/mailboxes/{U}", {"sync": True}); r = cli("copy-mailcow", "-mirror", "-host", SRC, U, data=exp); check("-mirror refused while syncing", r.returncode == 1 and "pause" in r.stdout, r)
    src.logout()
finally:
    subprocess.run(["docker", "stop", "-t", "2", SRC], capture_output=True)
    if any(b["address"] == U for b in adm("GET", "/mailboxes")[1]["mailboxes"]):
        adm("PATCH", f"/mailboxes/{U}", {"sync": True}); print("cleanup", adm("DELETE", f"/mailboxes/{U}?upstream=true"))
    print("at MXRoute:", len(call("GET", f"/domains/{DOMAIN}/email-accounts")[1]["data"]), "mailboxes")
