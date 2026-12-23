package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// secret reads NAME, or the file named by NAME_FILE (default def).
func secret(name, def string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v, nil
	}
	v, err := secretFile(name+"_FILE", def)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s is required", name)
	}
	return v, err
}

// masterPassword returns the password MXMail uses to store mail in Dovecot. Unless it is given as a
// file, it is created on the first start in the data folder, which Dovecot also reads.
func masterPassword(dir string) (string, error) {
	v, err := secretFile("MASTER_PASSWORD_FILE", "/run/secrets/master-pass")
	if err == nil || os.Getenv("MASTER_PASSWORD_FILE") != "" || !errors.Is(err, os.ErrNotExist) {
		return v, err
	}
	path := filepath.Join(dir, "master-pass")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw = []byte(rand.Text())
		err = writeFile(path, raw, 0o600)
	}
	return strings.TrimSpace(string(raw)), err
}

// prepare writes what Dovecot and Postfix wait for: a self-signed certificate, used when no real one is
// mounted, and the master user.
func prepare(dir, host, master string) error {
	cert, key := filepath.Join(dir, "tls", "cert.pem"), filepath.Join(dir, "tls", "key.pem")
	if _, err := os.Stat(cert); errors.Is(err, os.ErrNotExist) {
		c, k, err := selfSigned(host)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(cert), 0o755); err != nil {
			return err
		}
		if err := writeFile(key, k, 0o600); err != nil {
			return err
		}
		if err := writeFile(cert, c, 0o644); err != nil {
			return err
		}
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	sum := sha512.Sum512(append([]byte(master), salt...))
	line := "sync:{SSHA512}" + base64.StdEncoding.EncodeToString(append(sum[:], salt...)) + "\n"
	// Last: Dovecot starts once this file exists. Its login process is unprivileged, hence 644.
	return writeFile(filepath.Join(dir, "master-users"), []byte(line), 0o644)
}

func selfSigned(host string) (cert, key []byte, err error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, nil, err
	}
	t := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	c, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return nil, nil, err
	}
	p, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: p}), nil
}

// writeFile replaces the file in one step, so a reader never sees half of it.
func writeFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
