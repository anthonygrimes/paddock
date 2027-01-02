package lima

import (
	"testing"
)

func TestRecordPreset(t *testing.T) {
	dir := t.TempDir()
	newStub(t, `{"name":"paddock","status":"Stopped","dir":"`+dir+`"}`+"\n", "")
	inst, err := client.Instance(t.Context(), "paddock")
	if err != nil || inst.Preset != "" {
		t.Fatalf("Instance() = %+v, %v, want no preset", inst, err)
	}
	if err := client.RecordPreset(inst, "web"); err != nil {
		t.Fatal(err)
	}
	if inst, err := client.Instance(t.Context(), "paddock"); err != nil || inst.Preset != "web" {
		t.Errorf("Instance() = %+v, %v, want preset web", inst, err)
	}
	if all, err := client.Instances(t.Context()); err != nil || len(all) != 1 || all[0].Preset != "web" {
		t.Errorf("Instances() = %+v, %v, want one with preset web", all, err)
	}
	if err := client.RecordPreset(Instance{}, "web"); err == nil {
		t.Error("RecordPreset without a directory = nil, want an error")
	}
}
