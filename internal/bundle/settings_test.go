package bundle

import "testing"

func TestGameSettings(t *testing.T) {
	tables := Tables{}
	if err := GameSettings(map[string]string{"b": "2", "a": "1"}).Apply(tables); err != nil {
		t.Fatal(err)
	}
	want := `{"table":[{"id":1,"category":0,"delete_flg":0,"name":"a","value":"1"},{"id":2,"category":0,"delete_flg":0,"name":"b","value":"2"}]}`
	if got := string(tables[SettingsFile]); got != want {
		t.Fatalf("settings table:\n%s\nwant\n%s", got, want)
	}
	if err := GameSettings(nil).Apply(tables); err == nil {
		t.Fatal("an existing settings table must not be replaced silently")
	}
}
