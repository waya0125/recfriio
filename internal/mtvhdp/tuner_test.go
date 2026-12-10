// SPDX-License-Identifier: MIT
// Copyright (c) 2026 waya0125

package mtvhdp

import "testing"

func TestPLLFrame(t *testing.T) {
	cases := []struct {
		freqMHz int
		want    [5]uint8
	}{
		// UHF 19ch (509 MHz): lo = 566143 kHz -> 566143 * 28 / 4000 = 3963.001 -> 3963 (0x0f7b), UHF band=0x04 -> 0x84
		{509, [5]uint8{0x0f, 0x7b, 0x91, 0x84, 0xe3}},
		// UHF 13ch (473 MHz): lo = 530143 kHz -> 3711 (0x0e7f), band=0x04 -> 0x84
		{473, [5]uint8{0x0e, 0x7f, 0x91, 0x84, 0xe3}},
		// CATV C13 (111 MHz): lo = 168143 kHz < 279143 -> 1177 (0x0499), VHF-L band=0x01 -> 0x81
		{111, [5]uint8{0x04, 0x99, 0x91, 0x81, 0xe3}},
		// CATV C23 (225 MHz): lo = 282143 kHz in [279143, 526143) -> 1975 (0x07b7), VHF-H band=0x02 -> 0x82
		{225, [5]uint8{0x07, 0xb7, 0x91, 0x82, 0xe3}},
	}
	for _, tc := range cases {
		got := PLLFrame(tc.freqMHz)
		if got != tc.want {
			t.Errorf("PLLFrame(%d) = %x, want %x", tc.freqMHz, got, tc.want)
		}
	}
}
