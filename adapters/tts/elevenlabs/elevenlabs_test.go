package elevenlabs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func valid() *Options {
	o := DefaultOptions()
	o.APIKey, o.VoiceID = "key", "voice1"
	return o
}

func TestSynthesizeRequestShape(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/text-to-speech/voice1" || r.URL.Query().Get("output_format") != "mp3_44100_128" || r.Header.Get("xi-api-key") != "key" {
			t.Errorf("unexpected request %s %s %v", r.Method, r.URL, r.Header)
		}
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3audio"))
	}))
	defer srv.Close()
	o := valid()
	o.BaseURL, o.VoiceSettings = srv.URL+"/", map[string]any{"stability": 0.5}
	audio, ext, err := New(*o).Synthesize(context.Background(), "[whispers] hello", "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(audio)
	_ = audio.Close()
	if string(data) != "ID3audio" || ext != ".mp3" {
		t.Fatal(string(data), ext)
	}
	if got["text"] != "[whispers] hello" || got["model_id"] != "eleven_v4" || got["voice_settings"].(map[string]any)["stability"] != 0.5 {
		t.Fatalf("unexpected body: %v", got)
	}
	o.VoiceSettings = nil
	if audio, _, err = New(*o).Synthesize(context.Background(), "hi", ""); err != nil {
		t.Fatal(err)
	}
	_ = audio.Close()
	if _, ok := got["voice_settings"]; ok {
		t.Fatal("empty voice_settings sent")
	}
	if _, _, err = New(*o).Synthesize(context.Background(), "hi", "calm"); err == nil {
		t.Fatal("style silently dropped")
	}
}

func TestSynthesizeErrors(t *testing.T) {
	var status int
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	o := valid()
	o.BaseURL = srv.URL
	for _, c := range []struct {
		status     int
		body, want string
	}{
		{404, `{"detail":{"type":"not_found","code":"voice_not_found","message":"No such voice"}}`, "404: No such voice (voice_not_found)"},
		{401, `{"detail":{"status":"invalid_api_key","message":"Invalid API key"}}`, "401: Invalid API key (invalid_api_key)"},
		{422, `{"detail":[{"msg":"field required"}]}`, "field required"},
		{502, `upstream down`, "502: upstream down"},
		{500, ``, "500: empty response"},
	} {
		status, body = c.status, c.body
		_, _, err := New(*o).Synthesize(context.Background(), "x", "")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("want %q, got %v", c.want, err)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Options){
		"base url":   func(o *Options) { o.BaseURL = "ftp://x" },
		"api key":    func(o *Options) { o.APIKey = "" },
		"voice":      func(o *Options) { o.VoiceID = " " },
		"model":      func(o *Options) { o.Model = "" },
		"pcm":        func(o *Options) { o.OutputFormat = "pcm_16000" },
		"no timeout": func(o *Options) { o.Timeout = 0 },
	} {
		o := valid()
		mutate(o)
		if o.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
