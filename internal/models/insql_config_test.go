package models

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestInSQLConfig_JSONRoundTrip(t *testing.T) {
	want := DsInSQLConfig{
		Addr:         "10.44.19.10:1433",
		Database:     "Runtime",
		User:         "sa",
		Password:     "secret",
		TagName:      "Alloy_Feed_BOF_01.Temperature",
		PollInterval: 15,
		Timeout:      30,
	}

	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var got DsInSQLConfig
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON round trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestAlertDataSource_InSQLConfigSerializer(t *testing.T) {
	field, ok := reflect.TypeOf(AlertDataSource{}).FieldByName("InSQLConfig")
	if !ok {
		t.Fatal("AlertDataSource has no InSQLConfig field")
	}

	if tag := field.Tag.Get("gorm"); !strings.Contains(tag, "serializer:json") {
		t.Errorf("InSQLConfig gorm tag %q does not contain serializer:json", tag)
	}
	if tag := field.Tag.Get("json"); tag != "insqlConfig" {
		t.Errorf("InSQLConfig json tag = %q, want %q", tag, "insqlConfig")
	}

	ds := AlertDataSource{
		Type: "InSQL",
		InSQLConfig: DsInSQLConfig{
			Addr:     "10.44.19.10:1433",
			Database: "Runtime",
			User:     "sa",
			Password: "secret",
			TagName:  "SysCritErrCnt",
			Timeout:  30,
		},
	}
	data, err := json.Marshal(ds)
	if err != nil {
		t.Fatalf("json.Marshal(AlertDataSource) failed: %v", err)
	}
	if !strings.Contains(string(data), `"insqlConfig"`) {
		t.Errorf("marshaled AlertDataSource missing insqlConfig: %s", data)
	}

	var got AlertDataSource
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal(AlertDataSource) failed: %v", err)
	}
	if !reflect.DeepEqual(got.InSQLConfig, ds.InSQLConfig) {
		t.Errorf("InSQLConfig round trip mismatch: got %+v, want %+v", got.InSQLConfig, ds.InSQLConfig)
	}
}
