package host

import (
	"math"
	"strings"
	"testing"
	"time"
)

// diskstats_a -> diskstats_b, two seconds apart. Only the whole disks count
// (nvme0n1 and sda; not their partitions, nor loop, dm, md, zram or sr):
//
//	sectors a = (200000+400000) + (100000+50000)  =  750000
//	        b = (600000+800000) + (100000+250000) = 1750000   d = 1000000 sectors
//	bytes/s   = 1000000 * 512 / 2 = 256000000
const wantDiskBps = 256e6

// clocked is a reader over root whose clock the test steps.
func clocked(root string) (*Reader, *time.Time) {
	now := time.Unix(1_700_000_000, 0)
	r := NewReader(root)
	r.now = func() time.Time { return now }
	return r, &now
}

func TestDiskRateFromFixtures(t *testing.T) {
	root := fakeRoot(t, "stat_a.txt")
	put(t, root, "diskstats", fixture(t, "diskstats_a.txt"))
	r, now := clocked(root)
	in, err := r.Read()
	if err != nil || in.HasDiskIO || in.DiskBps != 0 {
		t.Fatalf("first read: %+v, %v", in, err)
	}
	*now = now.Add(2 * time.Second)
	put(t, root, "diskstats", fixture(t, "diskstats_b.txt"))
	if in, _ = r.Read(); !in.HasDiskIO || math.Abs(in.DiskBps-wantDiskBps) > 1e-6 {
		t.Errorf("DiskBps = %v (HasDiskIO %v), want %v", in.DiskBps, in.HasDiskIO, wantDiskBps)
	}
	// nothing moved: a rate of zero is a reading
	*now = now.Add(time.Second)
	if in, _ = r.Read(); !in.HasDiskIO || in.DiskBps != 0 {
		t.Errorf("idle: %+v", in)
	}
}

func TestDiskRateBrokenInput(t *testing.T) {
	root := fakeRoot(t, "stat_a.txt")
	r, now := clocked(root)
	step := func(content string) Info {
		t.Helper()
		*now = now.Add(time.Second)
		put(t, root, "diskstats", []byte(content))
		in, err := r.Read()
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	a, b := string(fixture(t, "diskstats_a.txt")), string(fixture(t, "diskstats_b.txt"))
	step(b)
	// counters that went backwards (a reboot of the counters, a disk removed): no rate, new baseline
	if in := step(a); in.HasDiskIO {
		t.Errorf("backwards: %+v", in)
	}
	if in := step(b); !in.HasDiskIO || math.Abs(in.DiskBps-2*wantDiskBps) > 1e-6 {
		t.Errorf("recovery: %+v", in)
	}
	for name, content := range map[string]string{
		"empty":    "",
		"text":     "hello\n8 0 sda x y z\n",
		"short":    "   8       0 sda 500 5 100000\n",
		"negative": "   8       0 sda 500 5 -1 300 100 1 -5 80 0 300 380\n",
		"huge":     "   8       0 sda 1 1 99999999999999999999999 1 1 1 1 1 0 1 1\n",
		"no disks": "   7       0 loop0 120 0 2400 30 0 0 0 0 0 40 30\n",
	} {
		if in := step(content); in.HasDiskIO || in.DiskBps != 0 {
			t.Errorf("%s: %+v", name, in)
		}
		if in := step(content); in.HasDiskIO || in.DiskBps != 0 {
			t.Errorf("%s, again: %+v", name, in)
		}
	}
	// an absurd jump is a fault in the source, not a reading
	step("   8       0 sda 1 0 0 1 1 0 0 1 0 1 1\n")
	if in := step("   8       0 sda 1 0 9000000000000000 1 1 0 0 1 0 1 1\n"); in.HasDiskIO {
		t.Errorf("absurd jump: %+v", in)
	}
	// the clock not moving (or going back) gives no rate
	r2, _ := clocked(root)
	put(t, root, "diskstats", []byte(a))
	r2.Read()
	put(t, root, "diskstats", []byte(b))
	if in, _ := r2.Read(); in.HasDiskIO {
		t.Errorf("no time passed: %+v", in)
	}
	// a file with no end of lines is cut off, not read for ever
	if _, ok := diskSectors(strings.Repeat("   8       0 sda 1 0 8 1 1 0 8 1 0 1 1\n", 100000)); !ok {
		t.Error("a long file gave no reading")
	}
}

func TestWholeDisk(t *testing.T) {
	for name, want := range map[string]bool{
		"sda": true, "sdab": true, "nvme0n1": true, "nvme10n2": true, "vda": true, "xvdb": true, "hdc": true, "mmcblk0": true,
		"sda1": false, "sdab12": false, "nvme0n1p2": false, "vda3": false, "xvdb1": false, "mmcblk0p1": false,
		"mmcblk0boot0": false, "loop0": false, "ram1": false, "zram0": false, "dm-0": false, "md0": false, "md127": false,
		"sr0": false, "fd0": false, "nbd0": false, "": false, "nvme0": false, "sd": false,
	} {
		if got := wholeDisk(name); got != want {
			t.Errorf("wholeDisk(%q) = %v, want %v", name, got, want)
		}
	}
}
