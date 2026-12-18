// Package download handles resumable-style verified file downloads with
// fallback URLs, checksum verification, and progress reporting.
package download

import (
	"fmt"
	"time"
)

// DownloadMessage identifies a progress message shared with the frontend.
type DownloadMessage int

const (
	MessageResuming DownloadMessage = iota
	MessageCancelled
	MessagePaused
	MessageAccelerationFallback
	MessageStarting
	MessageDownloading
	MessageCompleted
	MessageExtracting
	MessageInstalled
)

// Key returns the frontend translation key for the message.
func (m DownloadMessage) Key() string {
	switch m {
	case MessageResuming:
		return "progress.download.resuming"
	case MessageCancelled:
		return "progress.download.cancelled"
	case MessagePaused:
		return "progress.download.paused"
	case MessageAccelerationFallback:
		return "progress.download.accelerationFallback"
	case MessageStarting:
		return "progress.download.starting"
	case MessageDownloading:
		return "progress.download.downloading"
	case MessageCompleted:
		return "progress.download.completed"
	case MessageExtracting:
		return "progress.download.extracting"
	case MessageInstalled:
		return "progress.download.installed"
	default:
		return ""
	}
}

// Fallback returns the Chinese fallback text for the message.
func (m DownloadMessage) Fallback() string {
	switch m {
	case MessageResuming:
		return "继续下载"
	case MessageCancelled:
		return "下载已取消"
	case MessagePaused:
		return "已暂停"
	case MessageAccelerationFallback:
		return "加速下载失败，正在回退直连"
	case MessageStarting:
		return "开始下载"
	case MessageDownloading:
		return "下载中"
	case MessageCompleted:
		return "下载完成"
	case MessageExtracting:
		return "正在解压"
	case MessageInstalled:
		return "安装完成"
	default:
		return ""
	}
}

// Progress is the payload emitted on the download-progress event.
type Progress struct {
	ID         string  `json:"id"`
	Downloaded uint64  `json:"downloaded"`
	Total      *uint64 `json:"total"`
	Progress   *uint8  `json:"progress"`
	Speed      *uint64 `json:"speed"`
	Step       string  `json:"step"`
	Message    string  `json:"message"`
	MessageKey string  `json:"message_key"`
}

// Options carries the progress emission settings for a download.
type Options struct {
	ID      string
	Emit    func(Progress)
	Control *Control
}

// EmitProgress sends one progress event when an emitter is configured.
func (o *Options) EmitProgress(downloaded uint64, total *uint64, progress *uint8, speed *uint64, step string, message DownloadMessage) {
	if o == nil || o.Emit == nil {
		return
	}
	o.Emit(Progress{
		ID:         o.ID,
		Downloaded: downloaded,
		Total:      total,
		Progress:   progress,
		Speed:      speed,
		Step:       step,
		Message:    message.Fallback(),
		MessageKey: message.Key(),
	})
}

// SpeedMeter smooths transfer rates over progress samples.
type SpeedMeter struct {
	lastBytes uint64
	lastAt    time.Time
	smoothed  float64
}

// NewSpeedMeter creates a meter anchored at now.
func NewSpeedMeter(now time.Time) *SpeedMeter {
	return &SpeedMeter{lastAt: now}
}

// Update records bytes transferred by now and returns the smoothed rate.
func (m *SpeedMeter) Update(bytes uint64, now time.Time) *uint64 {
	elapsed := now.Sub(m.lastAt).Seconds()
	if elapsed < 0.1 {
		if m.smoothed > 0 {
			value := uint64(m.smoothed + 0.5)
			return &value
		}
		return nil
	}
	instant := float64(bytes-m.lastBytes) / elapsed
	if m.smoothed > 0 {
		m.smoothed = m.smoothed*0.6 + instant*0.4
	} else {
		m.smoothed = instant
	}
	m.lastBytes = bytes
	m.lastAt = now
	value := uint64(m.smoothed + 0.5)
	return &value
}

// Percent0To99 reserves 100 for the terminal progress event.
func Percent0To99(downloaded uint64, total *uint64) *uint8 {
	if total == nil {
		return nil
	}
	if *total == 0 {
		var zero uint8
		return &zero
	}
	pct := uint8(downloaded * 99 / *total)
	if pct > 99 {
		pct = 99
	}
	return &pct
}

func formatBytes(value uint64) string {
	return fmt.Sprintf("%d bytes", value)
}
