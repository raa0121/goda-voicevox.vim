package audio

import (
	"bytes"
	"encoding/binary"
	"io"
)

// InfoItem is a field of the LIST INFO chunk of a WAV file. ID is one of
// its four-letter IDs, such as "IART" (the artist) and "ICMT" (a comment).
type InfoItem struct {
	ID   string
	Text string
}

// WriteWAV writes pcm of format f as a WAV file, with a LIST INFO chunk of
// info when there is one.
//
// The data chunk is not padded to an even size: ReadHeader reads the PCM up
// to the end of the stream, and would take the pad for a sample. The PCM of
// 16 bits per sample is of an even size.
func WriteWAV(w io.Writer, f Format, pcm []byte, info ...InfoItem) error {
	list := infoChunk(info)
	blockAlign := f.ChannelCount * f.BitsPerSample / 8
	var h bytes.Buffer
	h.WriteString("RIFF")
	put32(&h, uint32(4+24+len(list)+8+len(pcm)))
	h.WriteString("WAVE")
	h.WriteString("fmt ")
	put32(&h, 16)
	put16(&h, 1)
	put16(&h, uint16(f.ChannelCount))
	put32(&h, uint32(f.SampleRate))
	put32(&h, uint32(f.SampleRate*blockAlign))
	put16(&h, uint16(blockAlign))
	put16(&h, uint16(f.BitsPerSample))
	h.Write(list)
	h.WriteString("data")
	put32(&h, uint32(len(pcm)))
	if _, err := w.Write(h.Bytes()); err != nil {
		return err
	}
	_, err := w.Write(pcm)
	return err
}

// infoChunk is the whole LIST chunk, or nothing without info. Every text
// ends with a NUL, and is padded to an even size as every chunk is.
func infoChunk(info []InfoItem) []byte {
	if len(info) == 0 {
		return nil
	}
	var body bytes.Buffer
	body.WriteString("INFO")
	for _, it := range info {
		text := append([]byte(it.Text), 0)
		body.WriteString(it.ID)
		put32(&body, uint32(len(text)))
		body.Write(text)
		if len(text)%2 == 1 {
			body.WriteByte(0)
		}
	}
	var list bytes.Buffer
	list.WriteString("LIST")
	put32(&list, uint32(body.Len()))
	list.Write(body.Bytes())
	return list.Bytes()
}

func put16(b *bytes.Buffer, v uint16) { b.Write(binary.LittleEndian.AppendUint16(nil, v)) }

func put32(b *bytes.Buffer, v uint32) { b.Write(binary.LittleEndian.AppendUint32(nil, v)) }
