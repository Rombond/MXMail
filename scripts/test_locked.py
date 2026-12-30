"""Sends mail and logs in while the database is being written. About a minute.

Runs its own Postfix and Dovecot with a fake relay and example.com: no MXRoute, no state/, no .env."""
import concurrent.futures, imaplib, os, pathlib, re, smtplib, ssl, subprocess, sys, tempfile, time

ROOT = pathlib.Path(__file__).resolve().parent.parent
SECONDS, USER = 25, "t@example.com"
tls = ssl.create_default_context(); tls.check_hostname = False; tls.verify_mode = ssl.CERT_NONE

def sh(*c, ok=True, **k):
    r = subprocess.run(c, capture_output=True, text=True, **k)
    if ok and r.returncode: raise RuntimeError(f"{c}\n{r.stdout}{r.stderr}")
    return (r.stdout + r.stderr).strip()

def port(name, p): return int(sh("docker", "port", name, str(p)).splitlines()[0].rsplit(":", 1)[1])

def scenario(kind, tmp):
    """kind: sync (what each sync writes) or admin (a change to an account)."""
    net = f"mxlocked-{os.getpid()}-{kind}"
    pf, dc, sink = net + "-postfix", net + "-dovecot", net + "-sink"
    # As MXMail leaves /data: only its owner and group 5000 can enter.
    tool = lambda *a: sh("docker", "run", "--rm", "--user", "1000:5000", "-v", net + ":/data", "-v", f"{tmp}/lockload:/lockload:ro", "--entrypoint", "/lockload", "mxlocked-postfix", *a)
    try:
        sh("docker", "network", "create", net); sh("docker", "volume", "create", net)
        sh("docker", "run", "--rm", "-v", net + ":/data", "--entrypoint", "sh", "mxlocked-postfix", "-c", "chown 1000:5000 /data; chmod 750 /data")
        tool("init", "/data/mail.db")
        common = ["--network", net, "-v", net + ":/data:ro", "-v", f"{tmp}/tls:/tls:ro"]
        sh("docker", "run", "-d", "--name", sink, "--network", net, "--network-alias", "sink", "--entrypoint", "smtp-sink", "mxlocked-postfix", "-u", "postfix", "0.0.0.0:587", "100")
        sh("docker", "run", "-d", "--name", dc, *common, "-v", "/dev/null:/etc/dovecot/master-users:ro", "--network-alias", "dovecot", "-p", "127.0.0.1::993", "mxlocked-dovecot")
        # The fake relay has no TLS, and one client connects a lot.
        sh("docker", "run", "-d", "--name", pf, *common, "-e", "MX_HOST=sink", "-p", "127.0.0.1::587", "--entrypoint", "sh", "mxlocked-postfix", "-c",
           "postconf -e smtp_tls_security_level=may smtpd_client_auth_rate_limit=0 smtpd_client_connection_rate_limit=0; exec /start.sh")
        smtp_port, imap_port = port(pf, 587), port(dc, 993)
        def smtp():
            s = smtplib.SMTP("127.0.0.1", smtp_port, timeout=30); s.starttls(context=tls); s.login(USER, "pw"); return s
        def imap():
            m = imaplib.IMAP4_SSL("127.0.0.1", imap_port, ssl_context=tls, timeout=30); m.login(USER, "pw"); m.logout()
        for left in range(40, -1, -1):
            try: smtp().quit(); imap(); break
            except Exception:
                if not left: raise
                time.sleep(.5)
        n = dict(accepted=0, smtp_failed=0, imap_ok=0, imap_failed=0)
        end = time.time() + SECONDS
        def send():
            s = None
            while time.time() < end:
                try: s = s or smtp(); s.sendmail(USER, ["x@example.net"], "Subject: t\r\n\r\nt"); n["accepted"] += 1
                except (smtplib.SMTPException, OSError): n["smtp_failed"] += 1; s = None
                time.sleep(.2)
        def login():
            while time.time() < end:
                try: imap(); n["imap_ok"] += 1
                except (imaplib.IMAP4.error, OSError): n["imap_failed"] += 1
                time.sleep(.3)
        with concurrent.futures.ThreadPoolExecutor() as ex:
            jobs = [ex.submit(tool, kind, "/data/mail.db", str(SECONDS)), ex.submit(send), ex.submit(login)]
            for j in jobs: j.result()
        log = lambda c: sh("docker", "logs", c)
        for _ in range(20):
            n["sent"] = log(pf).count("status=sent")
            if n["sent"] >= n["accepted"]: break
            time.sleep(1)
        n["mail_process_died"] = len(re.findall(r"smtpd?\[\d+\]: fatal", log(pf)))
        n["proxymap_died"] = len(re.findall(r"proxymap\[\d+\]: fatal", log(pf)))
        n["dovecot_locked"] = log(dc).count("query failed: database is locked")
        return jobs[0].result(), n
    finally:
        sh("docker", "rm", "-f", pf, dc, sink, ok=False); sh("docker", "volume", "rm", net, ok=False); sh("docker", "network", "rm", net, ok=False)

failed = False
def check(name, ok):
    global failed; failed |= not ok; print("PASS" if ok else "FAIL", name)

with tempfile.TemporaryDirectory() as tmp:
    os.mkdir(tmp + "/tls")
    with concurrent.futures.ThreadPoolExecutor() as ex:
        for j in [
            ex.submit(sh, "docker", "build", "-q", "-t", "mxlocked-postfix", str(ROOT / "postfix")),
            ex.submit(sh, "docker", "build", "-q", "-t", "mxlocked-dovecot", str(ROOT / "dovecot")),
            ex.submit(sh, "go", "build", "-o", tmp + "/lockload", "./cmd/lockload", cwd=ROOT / "backend", env={**os.environ, "CGO_ENABLED": "0"}),
            ex.submit(sh, "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=localhost", "-keyout", tmp + "/tls/key.pem", "-out", tmp + "/tls/cert.pem"),
        ]: j.result()
        jobs = {k: ex.submit(scenario, k, tmp) for k in ("sync", "admin")}
        for kind, j in jobs.items():
            writes, n = j.result(); print(f"{kind}: {writes}, {n}")
            check(f"{kind}: mail accepted, no session cut", n["accepted"] > 0 and n["smtp_failed"] == 0)
            check(f"{kind}: every accepted mail left", n["sent"] == n["accepted"])
            check(f"{kind}: every login worked", n["imap_ok"] > 0 and n["imap_failed"] == 0)
            check(f"{kind}: no mail process died", n["mail_process_died"] == 0)
            if kind == "sync": check("sync: database never locked", n["proxymap_died"] + n["dovecot_locked"] == 0)
sys.exit(failed)
