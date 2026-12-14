package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

func TestLocalGGUFImport(t *testing.T) {
	hs, s := newTestServer(t)
	data := make([]byte, 100)
	copy(data, "GGUF")
	data[4], data[8], data[16] = 3, 1, 1
	post := func(name string, b []byte, want int) string {
		t.Helper()
		r, err := http.Post(hs.URL+"/api/import?name="+name, "application/octet-stream", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != want {
			t.Fatalf("got %v for %q, expected %d", r.Status, name, want)
		}
		var result struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result.Model
	}
	post("broken.gguf", []byte("bad file"), 400)
	post("../bad.gguf", data, 400)
	post("model.exe", data, 400)
	name := post("my+file.gguf", data, 200)
	if name == "" || name != post("my+file.gguf", data, 200) {
		t.Fatal("import not stable")
	}
	all, err := s.Store.List()
	if err != nil || len(all) != 1 || all[0].Name.String() != name {
		t.Fatalf("import not selectable: %v %v", all, err)
	}
	path, err := s.Store.WeightsPath(all[0])
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, data) {
		t.Fatal("weights changed")
	}
}
