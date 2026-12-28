package engine

import (
	"os"
	"testing"
)

// TestBeyondFourGiB is opt-in because it writes about 4.2 GiB twice.
// It guards against 32-bit size and offset mistakes in streaming, staging
// and read-back over SFTP.
func TestBeyondFourGiB(t *testing.T) {
	if os.Getenv("PORT21_LARGE") != "1" {
		t.Skip("set PORT21_LARGE=1 with 10 GiB of free space")
	}
	const size = 4<<30 + 200<<20 + 7
	local, remote := t.TempDir(), t.TempDir()
	f, e := os.Create(local + "/huge.bin")
	check(t, e)
	_, e = f.WriteAt([]byte("head"), 0)
	check(t, e)
	_, e = f.WriteAt([]byte("past four gigabytes"), 4<<30+5)
	check(t, e)
	check(t, f.Truncate(size))
	check(t, f.Close())
	s := sftpFixture(t, remote)
	_, e = run(local, request{Op: "copy", Path: "huge.bin", To: "huge.bin", Ticket: "large-transfer-ticket-0001", Size: size, Dest: s})
	check(t, e)
	st, e := os.Stat(remote + "/huge.bin")
	check(t, e)
	if st.Size() != size {
		t.Fatal("size", st.Size())
	}
	a, e := run(local, request{Op: "hash", Path: "huge.bin"})
	check(t, e)
	b, e := run(local, request{Op: "hash", Path: "huge.bin", From: s})
	check(t, e)
	if a != b {
		t.Fatal("digest mismatch beyond 4 GiB")
	}
	left, e := os.ReadDir(remote)
	check(t, e)
	if len(left) != 1 {
		t.Fatal("staging file left", left)
	}
}
