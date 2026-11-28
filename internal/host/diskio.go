package host

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	sectorBytes   = 512     // /proc/diskstats counts 512-byte sectors, whatever the disk's own
	maxDiskstats  = 1 << 20 // bytes of /proc/diskstats read
	maxDiskLines  = 4096    // lines of it looked at
	maxDiskRate   = 1e12    // bytes/s; above this the counters are at fault, not the disks
	diskstatsCols = 10      // major minor name, then at least up to the sectors written
)

// readCapped reads at most max bytes of the file at path.
func readCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}

// digits reports whether s is one or more ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// wholeDisk reports whether a /proc/diskstats name is a physical disk as a
// whole: sda, vda, xvda, hda, nvme0n1, mmcblk0. Partitions are left out because
// their disk already counts them, and loop, ram, zram, dm, md and optical
// devices because they are not disks or sit on top of ones counted here.
func wholeDisk(name string) bool {
	for _, p := range []string{"xvd", "sd", "vd", "hd"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			if rest == "" {
				return false
			}
			for i := 0; i < len(rest); i++ {
				if rest[i] < 'a' || rest[i] > 'z' {
					return false
				}
			}
			return true
		}
	}
	if rest, ok := strings.CutPrefix(name, "nvme"); ok {
		ctrl, ns, found := strings.Cut(rest, "n")
		return found && digits(ctrl) && digits(ns)
	}
	if rest, ok := strings.CutPrefix(name, "mmcblk"); ok {
		return digits(rest)
	}
	return false
}

// diskSectors sums the sectors read and written by the whole disks listed in
// /proc/diskstats. ok is false when no line of a whole disk could be read.
func diskSectors(stats string) (total uint64, ok bool) {
	for n := 0; n < maxDiskLines && stats != ""; n++ {
		var line string
		line, stats, _ = strings.Cut(stats, "\n")
		f := strings.Fields(line)
		if len(f) < diskstatsCols || !wholeDisk(f[2]) {
			continue
		}
		rd, err1 := strconv.ParseUint(f[5], 10, 64)
		wr, err2 := strconv.ParseUint(f[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		total += rd + wr
		ok = true
	}
	return total, ok
}

// diskRate turns successive /proc/diskstats reads into bytes per second, read
// and written together. There is no rate on the first read, when the counters
// went backwards, when no time passed or when the figure is absurd; each read
// is the baseline of the next. The caller holds r.mu.
func (r *Reader) diskRate() (bps float64, ok bool) {
	b, err := readCapped(filepath.Join(r.root, "diskstats"), maxDiskstats)
	if err != nil {
		r.haveDisk = false
		return 0, false
	}
	sectors, found := diskSectors(string(b))
	if !found {
		r.haveDisk = false
		return 0, false
	}
	now := r.now()
	if r.haveDisk && sectors >= r.prevSectors {
		if dt := now.Sub(r.prevDiskAt).Seconds(); dt > 0 {
			if v := float64(sectors-r.prevSectors) * sectorBytes / dt; v <= maxDiskRate {
				bps, ok = v, true
			}
		}
	}
	r.prevSectors, r.prevDiskAt, r.haveDisk = sectors, now, true
	return bps, ok
}
