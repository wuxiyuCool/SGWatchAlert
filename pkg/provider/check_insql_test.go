package provider

import "testing"

func TestCheckDatasourceHealth_InSQL_Registered(t *testing.T) {
	factory, ok := datasourceFactories["InSQL"]
	if !ok {
		t.Fatal("datasourceFactories has no InSQL entry")
	}
	if factory == nil {
		t.Fatal("InSQL factory is nil")
	}
}
