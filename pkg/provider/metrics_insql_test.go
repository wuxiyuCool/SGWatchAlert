package provider

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseInSQLRows_FiltersDirtyData(t *testing.T) {
	ts := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	rows := []insqlRow{
		{DateTime: ts, TagName: "Alloy_Feed_BOF_01.Temperature", Value: math.NaN(), Quality: 0},
		{DateTime: ts, TagName: "Alloy_Feed_BOF_01.Temperature", Value: math.Inf(1), Quality: 0},
		{DateTime: ts, TagName: "Good_Tag.Flow", Value: 42.5, Quality: 1},
		{DateTime: ts, TagName: "", Value: 7.0, Quality: 0},
		{DateTime: ts, TagName: "Alloy_Feed_BOF_01.Temperature", Value: 68.3, Quality: 0},
	}

	got := parseInSQLRows(rows)
	if len(got) != 1 {
		t.Fatalf("expected 1 clean row, got %d: %+v", len(got), got)
	}
	if got[0].Value != 68.3 {
		t.Errorf("unexpected value: got %v, want 68.3", got[0].Value)
	}
	for _, key := range []string{"tag_name", "device_name"} {
		if _, ok := got[0].Labels[key]; !ok {
			t.Errorf("Labels missing key %q: %+v", key, got[0].Labels)
		}
	}
}

func TestParseInSQLRows_TimeAlignment(t *testing.T) {
	ts := time.Date(2026, 12, 2, 10, 30, 15, 123000000, time.UTC)
	rows := []insqlRow{
		{DateTime: ts, TagName: "Device01.Speed", Value: 12.0, Quality: 0},
	}

	got := parseInSQLRows(rows)
	if len(got) != 1 {
		t.Fatalf("expected 1 row, got %d", len(got))
	}
	if want := ts.UnixMilli(); got[0].Timestamp != want {
		t.Errorf("timestamp mismatch: got %d, want %d", got[0].Timestamp, want)
	}
}

func TestInSQLRingWindow(t *testing.T) {
	w := newRingWindow(3)
	for i := 1; i <= 5; i++ {
		w.Push(Metrics{Value: float64(i)})
	}

	got := w.Snapshot()
	if len(got) != 3 {
		t.Fatalf("expected 3 metrics in window, got %d", len(got))
	}
	for i, want := range []float64{3, 4, 5} {
		if got[i].Value != want {
			t.Errorf("index %d: got %v, want %v", i, got[i].Value, want)
		}
	}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(v int) {
			defer wg.Done()
			w.Push(Metrics{Value: float64(v)})
		}(i)
	}
	wg.Wait()
	if got := w.Snapshot(); len(got) != 3 {
		t.Errorf("window capacity changed after concurrent pushes: got %d, want 3", len(got))
	}
}

func TestInSQLReadOnly_WriteRejected(t *testing.T) {
	p := &InSQLProvider{}
	err := p.Write(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("Write should be rejected for read-only InSQL datasource")
	}
	if !strings.Contains(err.Error(), "read-only") {
		t.Errorf("error should mention read-only, got %q", err.Error())
	}
}
