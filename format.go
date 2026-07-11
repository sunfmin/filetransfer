package main

import (
	"fmt"
	"strconv"
)

func atoi(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func humanSpeed(n int64) string {
	if n <= 0 {
		return "—"
	}
	return humanBytes(n) + "/s"
}

func humanETA(sec int64) string {
	if sec <= 0 {
		return "—"
	}
	h, m, s := sec/3600, (sec%3600)/60, sec%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%02dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm%02ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func shorten(u string) string {
	if len(u) <= 60 {
		return u
	}
	return u[:40] + "…" + u[len(u)-17:]
}
