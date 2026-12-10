// SPDX-License-Identifier: MIT
// Copyright (c) 2026 waya0125

package mtvhdp

import (
	"errors"
	"fmt"
	"syscall"

	"github.com/waya0125/go-dtv/usbfs"
	"github.com/waya0125/recfriio/internal/asv5211"
)

// USB の ID（SKNET MonsterTV HDP V1 / SKNET HDTV-V1）
var (
	WarmID = usbfs.ID{Vendor: 0x3275, Product: 0x7010} // ファームが入った状態
	ColdID = usbfs.ID{Vendor: 0x1738, Product: 0x5211} // ファームの無い状態（ASV5211 のブート ROM）
)

const (
	streamEndpoint = 0x81
	urbCount       = 32
	urbSize        = 16384
	queueChunks    = 0x200000 * 20 / urbSize
)

// ErrNoDevice は使える MonsterTV HDP が無いこと。
var ErrNoDevice = errors.New("使える MonsterTV HDP（3275:7010）が見つからない")

// Device は開いた MonsterTV HDP V1。
type Device struct {
	USB    *usbfs.Device
	Bridge *asv5211.Bridge
	Tuner  *Tuner
}

// OpenDevice は path の MonsterTV HDP を開いてインターフェースを取る。
func OpenDevice(path string) (*Device, error) {
	paths := []string{path}
	if path == "" {
		found, err := usbfs.Find(WarmID)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, ErrNoDevice
		}
		paths = found
	}
	var last error
	for _, p := range paths {
		dev, err := open(p)
		if err == nil {
			return dev, nil
		}
		last = err
		if !errors.Is(err, syscall.EBUSY) {
			break
		}
	}
	return nil, last
}

func open(path string) (*Device, error) {
	id, err := usbfs.ReadID(path)
	if err != nil {
		return nil, err
	}
	if id != WarmID {
		return nil, fmt.Errorf("%s は %s（MonsterTV HDP は %s）", path, id, WarmID)
	}
	usb, err := usbfs.Open(path)
	if err != nil {
		return nil, err
	}
	if err := usb.Claim(0); err != nil {
		usb.Close()
		return nil, err
	}
	if err := usb.SetInterface(0, 0); err != nil {
		usb.Close()
		return nil, err
	}
	bridge := asv5211.New(usb)
	return &Device{USB: usb, Bridge: bridge, Tuner: NewTuner(bridge)}, nil
}

// StartStream は TS の非同期バルク受信を始める。
func (d *Device) StartStream() (*usbfs.Stream, error) {
	return d.USB.StartStream(streamEndpoint, urbCount, urbSize, queueChunks)
}

// StopStream は受信を止め、エンドポイントの halt を解く。
func (d *Device) StopStream(s *usbfs.Stream) error {
	s.Stop()
	return d.USB.ClearHalt(streamEndpoint)
}

// Close はチューナーを止め、USB のインターフェースと機器を閉じる。
func (d *Device) Close() error {
	var first error
	if err := d.Tuner.Close(); err != nil && first == nil {
		first = err
	}
	if err := d.USB.Close(); err != nil && first == nil {
		first = err
	}
	return first
}
