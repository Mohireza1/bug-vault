package services

import "testing"

func TestAppServiceInfo(t *testing.T) {
	info, err := NewAppService().Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Name == "" || info.Version == "" || info.OS == "" {
		t.Fatalf("incomplete info: %+v", info)
	}
}
