// Package audio reads the WAV that VOICEVOX CORE makes and plays it.
package audio

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Format is the PCM format of a WAV stream.
type Format struct {
	SampleRate    int
	ChannelCount  int
	BitsPerSample int
}

// ReadHeader reads the WAV header of r up to its data chunk, and returns
// the format and a reader of the PCM that follows.
//
// The size of the data chunk is not used: a streamed WAV is written before
// its length is known, so the PCM is read up to the end of r.
func ReadHeader(r io.Reader) (Format, io.Reader, error) {
	br := bufio.NewReader(r)
	var riff [12]byte
	if _, err := io.ReadFull(br, riff[:]); err != nil {
		return Format{}, nil, fmt.Errorf("wav: %w", err)
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return Format{}, nil, errors.New("wav: not a RIFF WAVE stream")
	}

	var f Format
	var haveFmt bool
	for {
		var hdr [8]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return Format{}, nil, fmt.Errorf("wav: no data chunk: %w", err)
		}
		id := string(hdr[0:4])
		size := binary.LittleEndian.Uint32(hdr[4:8])
		switch id {
		case "fmt ":
			if size < 16 {
				return Format{}, nil, fmt.Errorf("wav: fmt chunk of %d bytes", size)
			}
			var body [16]byte
			if _, err := io.ReadFull(br, body[:]); err != nil {
				return Format{}, nil, fmt.Errorf("wav: fmt chunk: %w", err)
			}
			if tag := binary.LittleEndian.Uint16(body[0:2]); tag != 1 {
				return Format{}, nil, fmt.Errorf("wav: format tag %d is not PCM", tag)
			}
			f = Format{
				ChannelCount:  int(binary.LittleEndian.Uint16(body[2:4])),
				SampleRate:    int(binary.LittleEndian.Uint32(body[4:8])),
				BitsPerSample: int(binary.LittleEndian.Uint16(body[14:16])),
			}
			if err := skip(br, int64(size)-16+int64(size%2)); err != nil {
				return Format{}, nil, fmt.Errorf("wav: fmt chunk: %w", err)
			}
			haveFmt = true
		case "data":
			if !haveFmt {
				return Format{}, nil, errors.New("wav: data chunk before fmt chunk")
			}
			return f, br, nil
		default:
			if err := skip(br, int64(size)+int64(size%2)); err != nil {
				return Format{}, nil, fmt.Errorf("wav: %q chunk: %w", id, err)
			}
		}
	}
}

func skip(r io.Reader, n int64) error {
	_, err := io.CopyN(io.Discard, r, n)
	return err
}
