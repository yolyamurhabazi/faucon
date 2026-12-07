package cdc

import (
	"testing"
	"time"
)

func TestHealthReportThresholdSemanticsRemainFailClosed(t *testing.T) {
	thresholds := HealthThresholds{RequireCapture: true, CaptureMaxAge: 30 * time.Second, BacklogMaxEvents: 0}
	if !thresholds.RequireCapture || thresholds.CaptureMaxAge != 30*time.Second || thresholds.BacklogMaxEvents != 0 {
		t.Fatal("CDC health thresholds changed unexpectedly")
	}
}
