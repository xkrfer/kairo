package tts

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestGeminiPCMEdgesAndMultipart(t *testing.T) {
	le := binary.LittleEndian
	pcm := make([]byte, 3200)
	for i := 0; i < len(pcm); i += 4 {
		le.PutUint16(pcm[i:], 16000)
		le.PutUint16(pcm[i+2:], 65536-16000)
	}
	part := func(b []byte) any {
		return map[string]any{"inlineData": map[string]any{"mimeType": "audio/L16;codec=pcm;rate=16000", "data": b}}
	}
	input, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{part(pcm[:1600]), part(pcm[1600:])}}}}})
	var got []byte
	err := readAudio(bytes.NewReader(input), "application/json", Gemini, requestSpec{}, false, func(a Audio) error {
		if a.Rate != 16000 {
			t.Fatal("bad sample rate")
		}
		got = append(got, a.Data...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(pcm) {
		t.Fatal("bad PCM size")
	}
	if le.Uint16(got) != 0 || le.Uint16(got[len(got)-2:]) != 0 {
		t.Fatal("abrupt start or stop")
	}
	if !bytes.Equal(got[480:2720], pcm[480:2720]) {
		t.Fatal("changed speech between fades")
	}
	if v := int16(le.Uint16(got[240:])); v < 7900 || v > 8100 {
		t.Fatalf("unexpected fade: %d", v)
	}
	if v := int16(le.Uint16(got[len(got)-242:])); v > -7900 || v < -8100 {
		t.Fatalf("unexpected fade: %d", v)
	}
}

func TestGeminiWAVDoesNotPlayHeaderOrMetadata(t *testing.T) {
	pcm := []byte{1, 2, 3, 4}
	data := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data\x04\x00\x00\x00")
	data = append(data, pcm...)
	data = append(data, []byte("LIST\x04\x00\x00\x00test")...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	got, rate, err := geminiPCM(data, "audio/wav")
	if err != nil || rate != 22050 || !bytes.Equal(got, pcm) {
		t.Fatal("WAV header or metadata in speech")
	}
	if _, _, err := geminiPCM(data[:46], "audio/wav"); err == nil {
		t.Fatal("accepted truncated WAV")
	}
	if _, _, err := geminiPCM(data[44:], "audio/mpeg"); err == nil {
		t.Fatal("treated compressed bytes as PCM")
	}
}
