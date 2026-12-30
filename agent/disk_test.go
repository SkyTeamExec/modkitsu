package main

import "testing"

func TestDiskTraffic(t *testing.T) {
	read, written := disks(`   8       0 sda 100 0 10 0 50 0 4 0 0 0 0
   8       1 sda1 90 0 9 0 40 0 3 0 0 0 0
 259       0 nvme0n1 1 0 6 0 1 0 1 0 0 0 0
   7       0 loop0 5 0 500 0 5 0 500 0 0 0 0
 253       0 dm-0 5 0 500 0 5 0 500 0 0 0 0
`, func(name string) bool { return name == "sda" || name == "nvme0n1" })
	if read != 16*512 || written != 5*512 {
		t.Fatalf("read %d, written %d", read, written)
	}
}
