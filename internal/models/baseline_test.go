package models

import (
	"encoding/json"
	"testing"
)

func TestBaselineMeta_TableName(t *testing.T) {
	if got := (BaselineMeta{}).TableName(); got != "baseline_meta" {
		t.Fatalf("TableName() = %q, want %q", got, "baseline_meta")
	}
}

func TestBaselineMeta_Fields(t *testing.T) {
	want := BaselineMeta{
		ID:              "bm-1",
		TenantId:        "tenant-1",
		TagCode:         "TC-001",
		DeviceName:      "device-1",
		DetectType:      "adtk",
		ADTKParam:       `{"window":10}`,
		BaselineVersion: 3,
		UpdateAt:        1700000000,
	}

	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var got BaselineMeta
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if got != want {
		t.Fatalf("JSON round-trip mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}
