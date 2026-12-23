package main

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstStart(t *testing.T) {
	dir := t.TempDir()
	master, err := masterPassword(dir)
	if err != nil || len(master) < 20 {
		t.Fatal(master, err)
	}
	if again, _ := masterPassword(dir); again != master {
		t.Error("the master password must survive a restart")
	}
	if err := prepare(dir, "mail.example.com", master); err != nil {
		t.Fatal(err)
	}
	c, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls/cert.pem"), filepath.Join(dir, "tls/key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Leaf.VerifyHostname("mail.example.com"); err != nil {
		t.Error(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "tls/cert.pem"))
	if err := prepare(dir, "mail.example.com", master); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "tls/cert.pem")); string(after) != string(before) {
		t.Error("the certificate must survive a restart")
	}
	if u, _ := os.ReadFile(filepath.Join(dir, "master-users")); !strings.HasPrefix(string(u), "sync:{SSHA512}") || strings.Contains(string(u), master) {
		t.Error("master-users holds a hash")
	}
}

func TestSecret(t *testing.T) {
	t.Setenv("X_PASSWORD", " abc ")
	if v, err := secret("X_PASSWORD", "/nonexistent"); v != "abc" || err != nil {
		t.Error(v, err)
	}
	t.Setenv("X_PASSWORD", "")
	if _, err := secret("X_PASSWORD", "/nonexistent"); err == nil || err.Error() != "X_PASSWORD is required" {
		t.Error(err)
	}
}
