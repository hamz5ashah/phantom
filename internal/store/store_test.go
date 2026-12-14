package store

import "testing"

func TestParseName(t *testing.T) {
	cases := map[string]string{
		"qwen3":         "registry.ollama.ai/library/qwen3:latest",
		"qwen3:0.6b":    "registry.ollama.ai/library/qwen3:0.6b",
		"user/model:v2": "registry.ollama.ai/user/model:v2",
		"hf.co/bartowski/Llama-3.2-1B-GGUF:Q4_K_M": "hf.co/bartowski/Llama-3.2-1B-GGUF:Q4_K_M",
		"https://huggingface.co/owner/repo":        "hf.co/owner/repo:latest",
	}
	for in, want := range cases {
		n, err := ParseName(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := n.Host + "/" + n.Namespace + "/" + n.Repo + ":" + n.Tag; got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
	for _, bad := range []string{"", "a/b/c/d", "../x", "a b"} {
		if _, err := ParseName(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if s := mustParse(t, "qwen3:0.6b").String(); s != "qwen3:0.6b" {
		t.Errorf("short name: %s", s)
	}
	if s := mustParse(t, "hf.co/a/b:Q8_0").String(); s != "hf.co/a/b:Q8_0" {
		t.Errorf("hf short name: %s", s)
	}
}

func mustParse(t *testing.T, s string) Name {
	n, err := ParseName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBlobPathRejectsBadDigests(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for _, d := range []string{"sha256:../../etc", "md5:abc", "sha256:XYZ"} {
		if _, err := s.BlobPath(d); err == nil {
			t.Errorf("%q should be rejected", d)
		}
	}
}

func TestParseNameRejectsURLChars(t *testing.T) {
	for _, n := range []string{"qwen3:0.6b?x=1", "qwen3:a#b", "user/mod%2fel:tag", `a\b`, "a b"} {
		if _, err := ParseName(n); err == nil {
			t.Errorf("ParseName(%q) should fail", n)
		}
	}
}

func TestBundledFallback(t *testing.T) {
	bundle := &Store{Dir: t.TempDir()}
	user := &Store{Dir: t.TempDir(), Bundled: bundle}
	name := mustParse(t, "qwen3:0.6b")
	weights := Layer{MediaType: MediaModel, Digest: "sha256:7f4030143c1c477224c5434f8272c662a8b042079a0a584f0a27a1684fe2e1fa"}
	m := &Manifest{SchemaVersion: 2, Layers: []Layer{weights}}
	if err := bundle.SaveManifest(name, m); err != nil {
		t.Fatal(err)
	}
	check := func(want *Store) {
		t.Helper()
		models, err := user.List()
		if err != nil || len(models) != 1 {
			t.Fatalf("list: %v, %v", models, err)
		}
		path, err := user.WeightsPath(models[0])
		expected, _ := want.BlobPath(weights.Digest)
		if err != nil || path != expected || user.IsBundled(models[0]) != (want == bundle) {
			t.Fatalf("wrong source %q: %v", path, err)
		}
	}
	check(bundle)
	if user.Delete(name.String()) == nil {
		t.Fatal("deleted starter")
	}
	if err := user.SaveManifest(name, m); err != nil {
		t.Fatal(err)
	}
	check(user)
	if err := user.Delete(name.String()); err != nil {
		t.Fatal(err)
	}
	check(bundle)
}

func TestPhantomAndOllamaLibraries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PHANTOM_MODELS", "")
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	s, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	n := mustParse(t, "phantom-only:1")
	if err := s.SaveManifest(n, &Manifest{}); err != nil {
		t.Fatal(err)
	}
	for i, other := range s.external {
		if err := other.SaveManifest(n, &Manifest{}); err != nil {
			t.Fatal(err)
		}
		name := mustParse(t, []string{"external:1", "ollama:1"}[i])
		if err := other.SaveManifest(name, &Manifest{}); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	all, err := reopened.List()
	if err != nil || len(all) != 3 {
		t.Fatalf("want 3 unique models, got %d: %v", len(all), err)
	}
	for _, m := range all {
		got, err := reopened.Get(m.Name.String())
		if err != nil || got.source != m.source || (m.Name == n) != (got.source == reopened) {
			t.Fatalf("wrong model source for %v", m.Name)
		}
	}
	if reopened.Delete("external:1") == nil {
		t.Fatal("wrote to external library")
	}
}
