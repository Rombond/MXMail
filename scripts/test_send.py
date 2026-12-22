import smtplib, time
from email.message import EmailMessage
from email.utils import make_msgid, formatdate
from common import *
def check(name, ok): print("PASS" if ok else "FAIL", name)
def refused(f, *exc):
    try: f(); return False
    except exc: return True
m = imap_local(); check("IMAP local login", True); print(m.list()[1]); m.logout()
check("IMAP wrong password refused", refused(lambda: imap_local(pw="wrong"), imaplib.IMAP4.error))
s = smtp_local()
check("SMTP no auth refused", refused(lambda: s.sendmail(ADDR, [ADDR], "x"), smtplib.SMTPException))
s = smtp_local(); s.login(ADDR, secret("local-pass"))
check("SMTP forged sender refused", refused(lambda: s.sendmail("other@" + DOMAIN, [ADDR], "x"), smtplib.SMTPException))
s = smtp_local(); s.login(ADDR, secret("local-pass"))
e = EmailMessage(); e["From"] = e["To"] = ADDR; e["Subject"] = "MXMail test"
e["Date"] = formatdate(); e["Message-ID"] = mid = make_msgid(domain=DOMAIN)
e.set_content("Prototype test: Postfix -> MXRoute -> Dovecot. éà"); s.send_message(e); s.quit()
print("sent", mid)
for _ in range(20):
    u = imap_up(); where = [b for b in ("INBOX", "INBOX.spam", "Junk") if mid in ids(u, b)]; u.logout()
    if where: break
    time.sleep(2)
check(f"arrived at MXRoute in {where}", bool(where))
