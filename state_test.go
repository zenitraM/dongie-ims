// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"slices"
	"testing"

	ims "github.com/damonto/ims-go"
	imsvoice "github.com/damonto/ims-go/ims/voice"
)

func TestMaskNumber(t *testing.T) {
	if got := maskNumber("+34600000099"); got != "+34•••••99" {
		t.Fatalf("got %q", got)
	}
	if got := maskNumber("123"); got != "•••" {
		t.Fatalf("got %q", got)
	}
}

func TestCallResults(t *testing.T) {
	s := newState("ring")
	add := func(callID string) {
		s.nextCall++
		s.calls = append(s.calls, &Call{ID: s.nextCall, callID: callID, Dir: "in", Result: "ringing"})
	}
	add("a")
	add("b")
	s.callEvent(ims.CallEvent{CallID: "a", State: imsvoice.CallStateActive})
	if e := s.callEvent(ims.CallEvent{CallID: "a", State: imsvoice.CallStateEnded}); e == nil || e.Result != "answered" {
		t.Fatalf("a: %+v", e)
	}
	if e := s.callEvent(ims.CallEvent{CallID: "b", State: imsvoice.CallStateEnded, Cause: "remote cancel"}); e == nil || e.Result != "missed" {
		t.Fatalf("b: %+v", e)
	}
	if e := s.callEvent(ims.CallEvent{CallID: "b", State: imsvoice.CallStateEnded}); e != nil {
		t.Fatalf("ended twice: %+v", e)
	}
	for i := 0; i < maxSMS+5; i++ {
		s.smsIncoming(ims.SMS{From: "x", Text: "y"})
	}
	if n := len(s.smsAfter(0)); n != maxSMS {
		t.Fatalf("sms cap: %d", n)
	}
	if n := len(s.smsAfter(uint64(maxSMS))); n != 5 {
		t.Fatalf("after: %d", n)
	}
}

func TestMSISDNsFromAssociatedURIs(t *testing.T) {
	tests := []struct {
		name string
		uris []string
		want []string
	}{
		{
			name: "empty",
			uris: nil,
			want: nil,
		},
		{
			name: "single tel",
			uris: []string{"tel:+34644333257"},
			want: []string{"+34644333257"},
		},
		{
			name: "angle brackets parameters and domain",
			uris: []string{
				"<sip:+34644333257@ims.mnc004.mcc214.3gppnetwork.org;user=phone>",
				"<tel:+34644333257;phone-context=+34>",
			},
			want: []string{"+34644333257"},
		},
		{
			name: "multisim sip and tel pairs",
			uris: []string{
				"<sip:+34644333257@ims.mnc004.mcc214.3gppnetwork.org>",
				"<tel:+34644333257>",
				"<sip:+34613092022@ims.mnc004.mcc214.3gppnetwork.org>",
				"<tel:+34613092022>",
			},
			want: []string{"+34644333257", "+34613092022"},
		},
		{
			name: "imsi only",
			uris: []string{
				"sip:214004123456789@ims.mnc004.mcc214.3gppnetwork.org",
				"tel:214004123456789",
			},
			want: nil,
		},
		{
			name: "mixed non global and global",
			uris: []string{
				"sip:214004123456789@ims.mnc004.mcc214.3gppnetwork.org",
				"tel:+34644333257",
			},
			want: []string{"+34644333257"},
		},
		{
			name: "sips and formatted number",
			uris: []string{"sips:+34-644-333-257@ims.example.org;user=phone"},
			want: []string{"+34644333257"},
		},
		{
			name: "unsupported scheme ignored",
			uris: []string{"imsi:214004123456789", "sip:+34644333257@ims.example.org"},
			want: []string{"+34644333257"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := msisdnsFromAssociatedURIs(tt.uris); !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetMSISDN(t *testing.T) {
	tests := []struct {
		name    string
		reg     ims.RegistrationInfo
		want    string
		wantAll []string
	}{
		{
			name: "network msisdn wins",
			reg: ims.RegistrationInfo{
				MSISDN:         "+34644333257",
				AssociatedURIs: []string{"tel:+34644333257"},
			},
			want: "+34644333257",
		},
		{
			name: "fallback from single associated uri",
			reg:  ims.RegistrationInfo{AssociatedURIs: []string{"<tel:+34644333257;phone-context=+34>"}},
			want: "+34644333257",
		},
		{
			name: "fallback from single sip associated uri",
			reg:  ims.RegistrationInfo{AssociatedURIs: []string{"<sip:+34644333257@ims.mnc004.mcc214.3gppnetwork.org>"}},
			want: "+34644333257",
		},
		{
			name: "multisim exposes all numbers",
			reg: ims.RegistrationInfo{AssociatedURIs: []string{
				"<sip:+34644333257@ims.mnc004.mcc214.3gppnetwork.org>",
				"<tel:+34644333257>",
				"<sip:+34613092022@ims.mnc004.mcc214.3gppnetwork.org>",
				"<tel:+34613092022>",
			}},
			want:    "+34644333257",
			wantAll: []string{"+34644333257", "+34613092022"},
		},
		{
			name: "duplicate numbers stay single",
			reg: ims.RegistrationInfo{AssociatedURIs: []string{
				"<sip:+34644333257@ims.mnc004.mcc214.3gppnetwork.org>",
				"<tel:+34644333257>",
			}},
			want: "+34644333257",
		},
		{
			name: "imsi only leaves msisdn empty",
			reg:  ims.RegistrationInfo{AssociatedURIs: []string{"sip:214004123456789@ims.mnc004.mcc214.3gppnetwork.org"}},
			want: "",
		},
		{
			name: "empty registration",
			reg:  ims.RegistrationInfo{},
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState("ring")
			s.setMSISDN(tt.reg)
			if s.snap.MSISDN != tt.want {
				t.Fatalf("msisdn: got %q, want %q", s.snap.MSISDN, tt.want)
			}
			if !slices.Equal(s.snap.MSISDNs, tt.wantAll) {
				t.Fatalf("msisdns: got %q, want %q", s.snap.MSISDNs, tt.wantAll)
			}
		})
	}
}

func TestSetDownClearsMSISDNs(t *testing.T) {
	s := newState("ring")
	s.snap.MSISDNs = []string{"+34644333257", "+34613092022"}
	s.setDown(nil)
	if s.snap.MSISDNs != nil {
		t.Fatalf("msisdns not cleared: %q", s.snap.MSISDNs)
	}
}
