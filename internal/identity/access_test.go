package identity

import "testing"

func TestClientIPAllowed(t *testing.T) {
	cases := []struct {
		cidrs []string
		addr  string
		want  bool
	}{
		{[]string{"10.0.0.0/8"}, "10.1.2.3:5678", true},
		{[]string{"10.0.0.0/8"}, "192.168.1.1:5678", false},
		{[]string{"*"}, "[2001:db8::1]:443", true},
		{[]string{"::/0"}, "[2001:db8::1]:443", true},
		{[]string{"0.0.0.0/0"}, "not-an-address", false},
	}
	for _, item := range cases {
		if got := ClientIPAllowed(item.cidrs, item.addr); got != item.want {
			t.Fatalf("cidrs=%v addr=%s got=%v", item.cidrs, item.addr, got)
		}
	}
}
