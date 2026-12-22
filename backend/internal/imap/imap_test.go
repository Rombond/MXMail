package imap

import "testing"

func TestSum(t *testing.T) {
	got := sum([]string{"* LIST () \"/\" Junk\r\n", "* STATUS Junk (MESSAGES 6 SIZE 924460)\r\n", "* STATUS \"My (folder)\" (MESSAGES 2 SIZE 40)\r\n"})
	if got != (Usage{8, 924500}) {
		t.Fatal(got)
	}
}
