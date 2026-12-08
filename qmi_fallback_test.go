// SPDX-License-Identifier: GPL-3.0-only
package main

import "testing"

func TestParseQMIPLMN(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want string
	}{
		{
			name: "home network single-digit MNC (Movistar ES)",
			out: `[/dev/wwan0qmi0] Successfully got home network:
	Home network:
		MCC: '214'
		MNC: '7'
		Description: 'Movistar'
	3GPP2 home network:
		MCC: '0'
		MNC: '0'`,
			want: "21407",
		},
		{
			name: "home network two-digit MNC",
			out: `[/dev/wwan0qmi0] Successfully got home network:
	Home network:
		MCC: '214'
		MNC: '22'
		Description: 'DIGI Spain'`,
			want: "21422",
		},
		{
			name: "serving system three-digit MNC",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	CS: 'attached'
	PS: 'attached'
	Selected network: '3gpp'
	Radio interfaces:
		[0]: 'lte'
	Current PLMN:
		MCC: '310'
		MNC: '260'
		Description: 'T-Mobile'
	3GPP cell ID: '12345678'
	LTE tracking area code: '4321'`,
			want: "310260",
		},
		{
			name: "skips 3GPP2 section before Home network",
			out: `[/dev/wwan0qmi0] Successfully got home network:
	3GPP2 home network:
		MCC: '310'
		MNC: '120'
	Home network:
		MCC: '214'
		MNC: '7'
		Description: 'Movistar'`,
			want: "21407",
		},
		{
			name: "rejects wrong section only (3GPP2)",
			out: `[/dev/wwan0qmi0] Successfully got home network:
	3GPP2 home network:
		MCC: '310'
		MNC: '120'`,
			want: "",
		},
		{
			name: "does not mix MCC and MNC across sections",
			out: `[/dev/wwan0qmi0] Successfully got home network:
	Home network:
		MCC: '214'
	3GPP2 home network:
		MNC: '00'`,
			want: "",
		},
		{
			name: "rejects empty MCC",
			out: `	Home network:
		MCC: ''
		MNC: '7'`,
			want: "",
		},
		{
			name: "rejects short MCC",
			out: `	Home network:
		MCC: '21'
		MNC: '7'`,
			want: "",
		},
		{
			name: "rejects non-digit MCC",
			out: `	Home network:
		MCC: '21a'
		MNC: '7'`,
			want: "",
		},
		{
			name: "rejects empty MNC",
			out: `	Home network:
		MCC: '214'
		MNC: ''`,
			want: "",
		},
		{
			name: "rejects non-digit MNC",
			out: `	Home network:
		MCC: '214'
		MNC: '7a'`,
			want: "",
		},
		{
			name: "rejects four-digit MNC",
			out: `	Home network:
		MCC: '214'
		MNC: '1234'`,
			want: "",
		},
		{
			name: "rejects empty output",
			out:  "",
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseQMIPLMN(tc.out); got != tc.want {
				t.Fatalf("parseQMIPLMN() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseQMIServingLTE(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		wantErr bool
	}{
		{
			name: "registered on LTE",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	CS: 'attached'
	PS: 'attached'
	Selected network: '3gpp'
	Radio interfaces:
		[0]: 'lte'
	Roaming status: 'off'`,
			wantErr: false,
		},
		{
			name: "registered with multi-RAT including LTE",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	Radio interfaces:
		[0]: 'umts'
		[1]: 'lte'
	Roaming status: 'off'`,
			wantErr: false,
		},
		{
			name: "not-registered rejected even with LTE interface",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'not-registered'
	Radio interfaces:
		[0]: 'lte'`,
			wantErr: true,
		},
		{
			name: "umts-only rejected even if data service capabilities mention lte",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	Radio interfaces:
		[0]: 'umts'
	Data service capabilities:
		[0]: 'lte'`,
			wantErr: true,
		},
		{
			name: "gsm-only rejected",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	Radio interfaces:
		[0]: 'gsm'`,
			wantErr: true,
		},
		{
			name: "empty radio interfaces rejected even if data capabilities list lte",
			out: `[/dev/wwan0qmi0] Successfully got serving system:
	Registration state: 'registered'
	Radio interfaces:
	Data service capabilities:
		[0]: 'lte'`,
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := parseQMIServingLTE(tc.out)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseQMIServingLTE() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestParseQMIIMEI(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want string
	}{
		{
			name: "valid 15-digit IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	ESN: 'unknown'
	IMEI: '358240051111110'
	MEID: 'unknown'
	IMEI Software Version: '01'`,
			want: "358240051111110",
		},
		{
			name: "valid 14-digit IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: '35824005111111'`,
			want: "35824005111111",
		},
		{
			name: "rejects short IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: '1234567890123'`,
			want: "",
		},
		{
			name: "rejects double-dash placeholder",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: '--'`,
			want: "",
		},
		{
			name: "rejects non-digit 15-char IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: '35824005111111a'`,
			want: "",
		},
		{
			name: "rejects repeated dashes",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: '---------------'`,
			want: "",
		},
		{
			name: "rejects empty IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	IMEI: ''`,
			want: "",
		},
		{
			name: "rejects missing IMEI",
			out: `[/dev/wwan0qmi0] Device IDs retrieved:
	ESN: 'unknown'`,
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseQMIIMEI(tc.out); got != tc.want {
				t.Fatalf("parseQMIIMEI() = %q, want %q", got, tc.want)
			}
		})
	}
}
