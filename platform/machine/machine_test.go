package machine

import "testing"

func TestTraffic(t *testing.T) {
	received, sent := traffic(`Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 9999 1 0 0 0 0 0 0 9999 1 0 0 0 0 0 0
  eth0: 100 1 0 0 0 0 0 0 20 1 0 0 0 0 0 0
  wlan0:7 1 0 0 0 0 0 0 5 1 0 0 0 0 0 0
docker0: 50 1 0 0 0 0 0 0 50 1 0 0 0 0 0 0
vethab1: 50 1 0 0 0 0 0 0 50 1 0 0 0 0 0 0
`)
	if received != 107 || sent != 25 {
		t.Fatalf("received %d, sent %d", received, sent)
	}
}
