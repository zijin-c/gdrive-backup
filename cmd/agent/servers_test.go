package main

import (
	"slices"
	"testing"

	"gbackup/internal/proto"
)

func TestServersFailover(t *testing.T) {
	s := newServers(Config{Server: "a"})
	s.failed("a")
	if s.current() != "a" {
		t.Fatal("moved away from the only panel")
	}
	if !s.set("a", []string{"a", "b/", "c"}) || !slices.Equal(s.all(), []string{"a", "b", "c"}) || s.set("a", []string{"b", "c"}) {
		t.Fatalf("list: %v", s.all())
	}
	s.probed("a", &proto.NodeInfo{Active: true, Term: 1})
	if s.current() != "a" || !s.seesActive() {
		t.Fatal("should stay with the active panel")
	}
	s.probed("c", &proto.NodeInfo{Active: true, Term: 2})
	if s.current() != "c" {
		t.Fatal("should follow the newer term")
	}
	s.probed("a", &proto.NodeInfo{Active: true, Term: 1})
	if s.current() != "c" {
		t.Fatal("went back to an outdated panel")
	}
	s.failed("a") // stale failure of a panel we already left
	if s.current() != "c" {
		t.Fatal("left a working panel")
	}
	s.failed("c")
	if s.current() != "a" {
		t.Fatalf("got %s", s.current())
	}
}

func TestSeparateMounts(t *testing.T) {
	mounts := `/dev/sda1 / ext4 rw 0 0
proc /proc proc rw 0 0
tmpfs /run tmpfs rw 0 0
/dev/sda2 /boot ext4 rw 0 0
/dev/sdb1 /home xfs rw 0 0
/dev/sdc1 /data ext4 rw 0 0
/dev/sdd1 /mnt/usb ext4 rw 0 0
/dev/sde1 /skip/me ext4 rw 0 0
/dev/loop0 /snap/core squashfs ro 0 0
tank/www /srv zfs rw 0 0
/dev/sda2 /boot ext4 rw 0 0`
	got := separateMounts(mounts, []string{"/", "/data"}, []string{"/skip", "*.log"})
	if want := []string{"/boot", "/home", "/srv"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
