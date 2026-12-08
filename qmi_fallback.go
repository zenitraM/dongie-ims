// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const qmiTimeout = 15 * time.Second

func isDigits(s string) bool {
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

// parseQMIIMEI extracts the IMEI from `qmicli --dms-get-ids` output.
func parseQMIIMEI(out string) string {
	v := qmiValue(out, "IMEI")
	if len(v) < 14 || len(v) > 16 || !isDigits(v) {
		return ""
	}
	return v
}

func lineIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// qmiSection returns the body of the first indented section matching any of
// the given headers (e.g. "Home network:" or "Current PLMN:").
func qmiSection(out string, headers ...string) string {
	var lines []string
	inSection := false
	sectionIndent := 0
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		indent := lineIndent(line)
		if !inSection {
			for _, h := range headers {
				if trimmed == h {
					inSection = true
					sectionIndent = indent
					break
				}
			}
			continue
		}
		if indent <= sectionIndent {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// parseQMIPLMN extracts MCC+MNC from `qmicli --nas-get-home-network` or
// `--nas-get-serving-system` output, zero-padding single-digit MNCs (e.g.
// MCC '214' + MNC '7' -> "21407").
func parseQMIPLMN(out string) string {
	sec := qmiSection(out, "Home network:", "Current PLMN:")
	if sec == "" {
		return ""
	}
	mcc := qmiValue(sec, "MCC")
	mnc := qmiValue(sec, "MNC")
	if len(mnc) == 1 {
		mnc = "0" + mnc
	}
	if len(mcc) != 3 || len(mnc) < 2 || len(mnc) > 3 || !isDigits(mcc) || !isDigits(mnc) {
		return ""
	}
	return mcc + mnc
}

// parseQMIServingLTE checks that `qmicli --nas-get-serving-system` reports
// registered state with LTE among its radio interfaces.
func parseQMIServingLTE(out string) error {
	reg := qmiValue(out, "Registration state")
	if reg != "registered" {
		return fmt.Errorf("modem registration state is %q, not registered", reg)
	}
	inRadio := false
	var radios []string
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Radio interfaces:") {
			inRadio = true
			continue
		}
		if !inRadio {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			if _, val, ok := strings.Cut(trimmed, ":"); ok {
				iface := strings.Trim(strings.TrimSpace(val), "'")
				if iface == "lte" {
					return nil
				}
				if iface != "" {
					radios = append(radios, iface)
				}
			}
			continue
		}
		if trimmed != "" {
			break
		}
	}
	if len(radios) > 0 {
		return fmt.Errorf("modem uses %q, not LTE", strings.Join(radios, ","))
	}
	return errors.New("modem has no LTE radio interface")
}

func runQMI(ctx context.Context, qmiDev, flag string) (string, error) {
	if qmiDev == "" {
		return "", errors.New("no QMI device configured")
	}
	cctx, cancel := context.WithTimeout(ctx, qmiTimeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, "qmicli", "-p", "-d", qmiDev, flag).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		if s != "" {
			return "", fmt.Errorf("qmicli %s: %w: %s", flag, err, s)
		}
		return "", fmt.Errorf("qmicli %s: %w", flag, err)
	}
	return s, nil
}

// qmiIMEI reads the modem IMEI via `qmicli --dms-get-ids`.
func qmiIMEI(ctx context.Context, qmiDev string) (string, error) {
	out, err := runQMI(ctx, qmiDev, "--dms-get-ids")
	if err != nil {
		return "", err
	}
	imei := parseQMIIMEI(out)
	if imei == "" {
		return "", errors.New("qmicli returned no IMEI")
	}
	return imei, nil
}

// qmiSIMCode reads the home network MCC+MNC via `qmicli --nas-get-home-network`.
func qmiSIMCode(ctx context.Context, qmiDev string) (string, error) {
	out, err := runQMI(ctx, qmiDev, "--nas-get-home-network")
	if err != nil {
		return "", err
	}
	code := parseQMIPLMN(out)
	if code == "" {
		return "", errors.New("qmicli returned no home network PLMN")
	}
	return code, nil
}

// qmiLTEReady verifies LTE registration via `qmicli --nas-get-serving-system`.
func qmiLTEReady(ctx context.Context, qmiDev string) error {
	out, err := runQMI(ctx, qmiDev, "--nas-get-serving-system")
	if err != nil {
		return err
	}
	return parseQMIServingLTE(out)
}
