// SPDX-License-Identifier: MIT
// Copyright (c) 2026 waya0125

// Package mtvhdp は SKNET MonsterTV HDP V1（3275:7010、ASV5211 + ASIE5606 + 57.143MHz IF PLL チューナー）を制御する。
//
// QRS-UT100B（3275:7020、4MHz Low-IF ソニーシリコンチューナー）とはフロントエンドが異なるため、
// 復調器初期化とチューナー選局を独立パッケージとして分離している。
package mtvhdp

import (
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/waya0125/recfriio/internal/asv5211"
)

const (
	I2CDemod    uint8 = 0x20 // 東芝 TC9050x 系復調部
	I2CTuner    uint8 = 0xc0 // 57.143 MHz IF 5 バイト PLL チューナー（復調部の 0xfe 経由）
	I2CCardHDUS uint8 = 0x5a // ASIE5606（HDUS 基板）
	I2CCardHDP  uint8 = 0x4a // ASIE5606（HDP 基板）
)

const (
	gpioTunerPower uint8 = 0x08
	gpioCardReset  uint8 = 0x11
	gpioD4         uint8 = 0xd4
	gpioD5         uint8 = 0xd5
	gpioFB         uint8 = 0xfb
)

const (
	tcAGC1     uint8 = 0x01
	tc1C       uint8 = 0x1c
	tc1E       uint8 = 0x1e
	tc1F       uint8 = 0x1f
	tcAGC23    uint8 = 0x23
	tcAGC25    uint8 = 0x25
	tcCNHigh   uint8 = 0x8b
	tcRepeater uint8 = 0xfe
)

const (
	cardCtrl     uint8 = 0x00
	cardTS4      uint8 = 0x04
	cardTSMode   uint8 = 0x05
	cardIdentity uint8 = 0x09
	cardTSKey    uint8 = 0x10
	cardTS80     uint8 = 0x80
)

const (
	filterControl uint8 = 0x40
	filterXPIDMin uint8 = 0x41
	filterXPIDMax uint8 = 0x43
)

// SKNET MonsterTV HDP V1（57.143 MHz IF）向け復調部初期値（SKNET_HDTV_V1_BDA.sys / Hdus.cpp 準拠）
var demodInit = [][2]uint8{
	{0x01, 0x40}, {0x01, 0x00}, {0x02, 0x00}, {0x03, 0x00}, {0x04, 0x00}, {0x05, 0x00},
	{0x06, 0x00}, {0x07, 0x00}, {0x08, 0x00}, {0x0c, 0x00}, {0x11, 0x21}, {0x12, 0x0b},
	{0x13, 0x2c}, {0x14, 0x0a}, {0x15, 0x40}, {0x16, 0x0a}, {0x17, 0x70}, {0x18, 0x31},
	{0x19, 0x13}, {0x1a, 0x31}, {0x1b, 0x13}, {0x1c, 0x2a}, {0x1d, 0xaa}, {0x1e, 0xa2},
	{0x1f, 0x08}, {0x20, 0x00}, {0x21, 0xff}, {0x22, 0x80}, {0x23, 0x4c}, {0x24, 0x4c},
	{0x25, 0x00}, {0x26, 0x00}, {0x27, 0x0c}, {0x28, 0x60}, {0x29, 0x6b}, {0x2a, 0x40},
	{0x2b, 0x40}, {0x2c, 0xff}, {0x2d, 0x00}, {0x2e, 0xff}, {0x2f, 0x00}, {0x30, 0x28},
	{0x31, 0x0f}, {0x32, 0xa0}, {0x34, 0x3f}, {0x38, 0x01}, {0x39, 0x70}, {0x3a, 0x2d},
	{0x3b, 0x21}, {0x3c, 0x3f}, {0x3d, 0x10}, {0x3e, 0x08}, {0x3f, 0x0c}, {0x40, 0x0c},
	{0x41, 0x00}, {0x42, 0x00}, {0x43, 0x4f}, {0x44, 0xff}, {0x46, 0x20}, {0x47, 0x00},
	{0x48, 0x90}, {0x49, 0xe6}, {0x4a, 0x02}, {0x4b, 0x54}, {0x4c, 0x00}, {0x50, 0x00},
	{0x51, 0x58}, {0x52, 0x20}, {0x54, 0x57}, {0x55, 0xf1}, {0x56, 0x20}, {0x57, 0x70},
	{0x58, 0x60}, {0x5c, 0x50}, {0x5d, 0x00}, {0x5f, 0x80}, {0x70, 0x18}, {0x71, 0x00},
	{0x72, 0x00}, {0x75, 0x22}, {0x76, 0x00}, {0x77, 0x01}, {0x7c, 0x00}, {0x7d, 0x52},
	{0xba, 0x00}, {0xbb, 0x00}, {0xbc, 0x00}, {0xc2, 0x00}, {0xc7, 0x00}, {0xe4, 0x1a},
}

// Tuner は MonsterTV HDP V1 のチューナー部。
type Tuner struct {
	b        *asv5211.Bridge
	CardAddr uint8
	Sleep    func(time.Duration)
	Log      io.Writer
	open     bool
}

// NewTuner は b に命令を送るチューナーを作る。
func NewTuner(b *asv5211.Bridge) *Tuner {
	return &Tuner{b: b, Sleep: time.Sleep, Log: io.Discard}
}

func (t *Tuner) wait(ms int) { t.Sleep(time.Duration(ms) * time.Millisecond) }

type errs struct{ err error }

func (e *errs) do(err error) {
	if e.err == nil && err != nil {
		e.err = err
	}
}

func (t *Tuner) regWrite(e *errs, addr, reg, value uint8) {
	if e.err != nil {
		return
	}
	_, err := t.b.RegWrite(addr, reg, value)
	e.do(err)
}

func (t *Tuner) regRead(e *errs, addr, reg uint8) uint8 {
	if e.err != nil {
		return 0
	}
	v, _, err := t.b.RegRead(addr, reg)
	e.do(err)
	return v
}

func (t *Tuner) gpio(e *errs, mask, value uint8) {
	if e.err == nil {
		e.do(t.b.GPIO(mask, value))
	}
}

func (t *Tuner) tunerSend(e *errs, bytes ...uint8) {
	if e.err == nil {
		e.do(t.b.I2CWrite(I2CDemod, append([]uint8{tcRepeater, I2CTuner}, bytes...)))
	}
}

// PLLFrame は SKNET_HDTV_V1_BDA.sys（@ 0x1c27c）準拠の 5 バイト PLL フレームを返す。
// 1/7 MHz ステップ（28/4000）、IF = 57.143 MHz。
func PLLFrame(freqMHz int) [5]uint8 {
	loKHz := uint32(freqMHz*1000) + 57143
	num := uint64(loKHz) * 28
	div := uint16(num / 4000)
	if num%4000 > 2000 {
		div++
	}
	var band uint8 = 0x04 // UHF ('u')
	switch {
	case loKHz < 279143:
		band = 0x01 // VHF-L ('v')
	case loKHz < 526143:
		band = 0x02 // VHF-H / mid ('s')
	}
	return [5]uint8{
		uint8((div >> 8) & 0x7f),
		uint8(div & 0xff),
		0x91,
		0x80 | band,
		0xe3,
	}
}

// Frequency はチャンネルの中心周波数（MHz）を返す。
func Frequency(channel int, catv bool) (int, error) {
	if !catv {
		if channel < 13 || channel > 62 {
			return 0, fmt.Errorf("UHF のチャンネル %d は 13..62 の外", channel)
		}
		return 473 + (channel-13)*6, nil
	}
	switch {
	case channel < 13 || channel > 63:
		return 0, fmt.Errorf("CATV のチャンネル %d は 13..63 の外", channel)
	case channel <= 22:
		return 111 + (channel-13)*6, nil
	case channel == 23:
		return 225, nil
	case channel <= 27:
		return 233 + (channel-24)*6, nil
	default:
		return 225 + (channel-23)*6, nil
	}
}

// Open はチューナーの電源を入れ、57.143 MHz IF 復調部と ASIE5606 を初期化する。
func (t *Tuner) Open() error {
	fmt.Fprint(t.Log, "opening MonsterTV HDP...")
	t.CardAddr = I2CCardHDUS
	var tsMode uint8
	var e errs

	if _, err := t.b.CustomerInfo(); err != nil {
		e.do(err)
	}
	if e.err == nil {
		_, err := t.b.SysCtrlRead(0x0002)
		e.do(err)
	}
	t.gpio(&e, gpioFB, 0x07)
	if e.err == nil {
		e.do(t.b.GPIOEx(0x02, 0x00))
	}
	t.gpio(&e, gpioD4, 0x00)
	t.gpio(&e, gpioTunerPower, gpioTunerPower)
	t.wait(50)
	if e.err == nil {
		_, err := t.b.SysCtrlRead(0x0002)
		e.do(err)
	}

	t.gpio(&e, gpioTunerPower, gpioTunerPower)
	t.wait(50)
	t.gpio(&e, gpioTunerPower, 0x00)
	t.wait(150)
	t.gpio(&e, gpioCardReset, 0xff)
	t.wait(50)
	t.gpio(&e, gpioD5, 0x00)
	t.wait(50)
	t.gpio(&e, gpioD5, 0xff)
	t.wait(100)

	for _, rv := range demodInit {
		t.regWrite(&e, I2CDemod, rv[0], rv[1])
	}

	t.gpio(&e, gpioCardReset, 0xff)
	t.wait(50)
	t.gpio(&e, gpioCardReset, 0x00)
	t.wait(50)
	t.gpio(&e, gpioCardReset, 0xff)
	t.wait(100)

	if e.err == nil {
		identity, ok, err := t.b.RegRead(t.CardAddr, cardIdentity)
		e.do(err)
		if e.err == nil && !ok {
			t.CardAddr = I2CCardHDP
			identity, _, err = t.b.RegRead(t.CardAddr, cardIdentity)
			e.do(err)
		}
		if identity&7 == 6 {
			tsMode = 0x80 // DES
		}
	}
	if e.err == nil {
		_, err := t.b.HighSpeed()
		e.do(err)
	}
	t.wait(30)

	t.regWrite(&e, t.CardAddr, cardTSMode, tsMode)
	for reg := uint8(cardTSKey); reg < cardTSKey+0x10; reg++ {
		t.regWrite(&e, t.CardAddr, reg, 0x00)
	}
	if e.err != nil {
		fmt.Fprintln(t.Log, "failed.")
		return e.err
	}
	if tsMode != 0x80 {
		fmt.Fprintln(t.Log, "failed.")
		return errors.New("ASIE5606 が DES の版ではない（この版の USB 転送の暗号は扱えない）")
	}
	t.open = true
	fmt.Fprintln(t.Log, "done.")
	return nil
}

// Tune は周波数 freqMHz に 5 バイト PLL フレームで選局し、TS ストリームを開始する。
func (t *Tuner) Tune(freqMHz int) error {
	if !t.open {
		return errors.New("チューナーを開いていない")
	}
	var e errs
	fmt.Fprintf(t.Log, "freq = %d\n", freqMHz)
	const xpidMin, xpidMax = 0x1fff, 0x1fff

	t.regWrite(&e, I2CDemod, tc1C, t.regRead(&e, I2CDemod, tc1C)&0xfb|0x38)
	t.regWrite(&e, I2CDemod, tcAGC25, 0x00)
	t.regWrite(&e, I2CDemod, tcAGC23, 0x4d)
	t.regWrite(&e, I2CDemod, tc1E, 0xaa)
	t.regWrite(&e, I2CDemod, tc1F, 0xa8)

	pll := PLLFrame(freqMHz)
	t.tunerSend(&e, pll[0], pll[1], pll[2], pll[3], pll[4])

	t.regWrite(&e, I2CDemod, tc1E, 0xa2)
	t.regWrite(&e, I2CDemod, tc1F, 0x08)
	t.regWrite(&e, I2CDemod, tcAGC1, 0x40)
	t.regWrite(&e, I2CDemod, tcAGC23, 0x4c)

	if e.err == nil {
		e.do(t.b.FilterReset(0, 1))
	}
	if e.err == nil {
		v, err := t.b.FilterRead(filterControl)
		e.do(err)
		if e.err == nil {
			e.do(t.b.FilterWrite8(filterControl, v|0x0f))
		}
	}
	if e.err == nil {
		e.do(t.b.FilterWrite16(filterXPIDMin, xpidMin))
	}
	if e.err == nil {
		e.do(t.b.FilterWrite16(filterXPIDMax, xpidMax))
	}
	if e.err == nil {
		e.do(t.b.StreamStart(0))
	}
	if e.err != nil {
		return e.err
	}
	t.wait(100)
	return nil
}

// CNR は復調部の C/N（dB）と 24 ビットの生の値を返す。
func (t *Tuner) CNR() (float64, uint32, error) {
	if !t.open {
		return 0, 0, errors.New("チューナーを開いていない")
	}
	var raw uint32
	for i := uint8(0); i < 3; i++ {
		v, ok, err := t.b.RegRead(I2CDemod, tcCNHigh+i)
		if err != nil {
			return 0, 0, err
		}
		if !ok {
			return 0, 0, nil
		}
		raw = (raw << 8) | uint32(v)
	}
	if raw == 0 {
		return 0, 0, nil
	}
	p := 10 * math.Log10(5505024/float64(raw))
	cnr := (0.000024*p-0.0016)*p*p*p + (0.0398*p+0.5491)*p + 3.0965
	if cnr < 0 {
		cnr = 0
	}
	return cnr, raw, nil
}

// Close は TS 受信とチューナー電源を止める。
func (t *Tuner) Close() error {
	if !t.open {
		return nil
	}
	fmt.Fprint(t.Log, "closing MonsterTV HDP...")
	t.open = false
	var e errs
	if e.err == nil {
		e.do(t.b.StreamStop(0))
	}
	if e.err == nil {
		e.do(t.b.FilterReset(0, 1))
	}
	t.regWrite(&e, t.CardAddr, cardTS80, 0x00)
	t.regWrite(&e, t.CardAddr, cardTS4, 0x00)
	t.regWrite(&e, t.CardAddr, cardCtrl, 0x00)
	t.gpio(&e, gpioD4, 0x00)
	t.gpio(&e, gpioTunerPower, gpioTunerPower)
	if e.err != nil {
		fmt.Fprintln(t.Log, "failed.")
		return e.err
	}
	fmt.Fprintln(t.Log, "done.")
	return nil
}
