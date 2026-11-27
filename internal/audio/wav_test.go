package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestWriteThenRead(t *testing.T) {
	f := Format{SampleRate: 24000, ChannelCount: 1, BitsPerSample: 16}
	pcm := []byte{1, 2, 3, 4, 5, 6}
	var buf bytes.Buffer
	if err := WriteWAV(&buf, f, pcm); err != nil {
		t.Fatal(err)
	}
	got, r, err := ReadHeader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got != f {
		t.Errorf("format = %+v, want %+v", got, f)
	}
	data, _ := io.ReadAll(r)
	if !bytes.Equal(data, pcm) {
		t.Errorf("pcm = %v, want %v", data, pcm)
	}
}

// A streamed WAV does not know its sizes, and may carry other chunks.
func TestReadHeaderSkipsChunksAndIgnoresSizes(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(0xFFFFFFFF))
	b.WriteString("WAVE")
	b.WriteString("LIST")
	binary.Write(&b, binary.LittleEndian, uint32(3))
	b.Write([]byte{9, 9, 9, 0}) // padded to an even size
	b.WriteString("fmt ")
	binary.Write(&b, binary.LittleEndian, uint32(18))
	binary.Write(&b, binary.LittleEndian, []uint16{1, 2})
	binary.Write(&b, binary.LittleEndian, []uint32{48000, 48000 * 4})
	binary.Write(&b, binary.LittleEndian, []uint16{4, 16, 0})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(0xFFFFFFFF))
	b.Write([]byte{7, 8})

	f, r, err := ReadHeader(&b)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Format{SampleRate: 48000, ChannelCount: 2, BitsPerSample: 16}); f != want {
		t.Errorf("format = %+v, want %+v", f, want)
	}
	data, _ := io.ReadAll(r)
	if !bytes.Equal(data, []byte{7, 8}) {
		t.Errorf("pcm = %v", data)
	}
}

func TestReadHeaderErrors(t *testing.T) {
	for name, in := range map[string]string{
		"empty":   "",
		"not wav": "RIFF\x00\x00\x00\x00AVI ",
		"no data": "RIFF\x00\x00\x00\x00WAVE",
		"no fmt":  "RIFF\x00\x00\x00\x00WAVEdata\x00\x00\x00\x00",
	} {
		if _, _, err := ReadHeader(bytes.NewReader([]byte(in))); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
