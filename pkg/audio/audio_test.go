package audio

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestG711Decode(t *testing.T) {
	// Silence in mu-law is 0xFF
	silence := []byte{0xFF, 0xFF, 0xFF, 0xFF}
	pcm := DecodePCMU(silence)
	require.Equal(t, 4, len(pcm))
	// In mu-law, 0xFF decodes to 0 (or near 0)
	assert.Equal(t, int16(0), pcm[0])

	// Non-zero test
	data := []byte{0x00, 0x80, 0x7F, 0xFF}
	pcm = DecodePCMU(data)
	assert.Equal(t, 4, len(pcm))

	// A-law silence test (0xD5 is silence in a-law)
	silenceAlaw := []byte{0xD5, 0xD5, 0xD5, 0xD5}
	pcmAlaw := DecodePCMA(silenceAlaw)
	require.Equal(t, 4, len(pcmAlaw))
	assert.Equal(t, int16(8), pcmAlaw[0])
}

func TestG711Transcode(t *testing.T) {
	silencePCMU := []byte{0xFF, 0xFF, 0xFF, 0xFF}
	pcma := TranscodePCMUToPCMA(silencePCMU)
	require.Equal(t, 4, len(pcma))

	pcmuBack := TranscodePCMAToPCMU(pcma)
	require.Equal(t, 4, len(pcmuBack))

	assert.Nil(t, TranscodePCMUToPCMA(nil))
	assert.Nil(t, TranscodePCMAToPCMU(nil))
}

func TestResampling(t *testing.T) {
	src := []int16{0, 100, 200, 300}
	resampled16k := Resample8kTo16k(src)
	assert.Equal(t, 8, len(resampled16k))
	assert.Equal(t, int16(0), resampled16k[0])
	assert.Equal(t, int16(50), resampled16k[1])
	assert.Equal(t, int16(100), resampled16k[2])

	resampled32k := Resample8kTo32k(src)
	assert.Equal(t, 16, len(resampled32k))
	assert.Equal(t, int16(0), resampled32k[0])
}

func TestTranscoder(t *testing.T) {
	var aacFrames [][]byte
	var aacPTS []time.Duration

	transcoder := NewTranscoder(func(au []byte, pts time.Duration) {
		aacFrames = append(aacFrames, au)
		aacPTS = append(aacPTS, pts)
	})

	// Feed 2000 bytes of PCMU audio (8000 Hz)
	// 2000 bytes * 2 (16k) = 4000 PCM samples >= 3 full AAC frames of 1024 samples
	pcmuChunk := make([]byte, 160) // 20ms chunks (standard RTP packet size)
	for i := range pcmuChunk {
		pcmuChunk[i] = 0xFF // Silence
	}

	for i := 0; i < 20; i++ {
		err := transcoder.ProcessPCMU(pcmuChunk)
		require.NoError(t, err)
	}

	// We should have received at least 1-2 AAC frames
	assert.NotEmpty(t, aacFrames)
	for _, frame := range aacFrames {
		assert.NotEmpty(t, frame)
	}
}

func TestTranscoderPCMA(t *testing.T) {
	var aacFrames [][]byte
	transcoder := NewTranscoder(func(au []byte, pts time.Duration) {
		aacFrames = append(aacFrames, au)
	})
	defer transcoder.Close()

	pcmaChunk := make([]byte, 160)
	for i := range pcmaChunk {
		pcmaChunk[i] = 0xD5 // A-law silence
	}

	for i := 0; i < 20; i++ {
		err := transcoder.ProcessPCMA(pcmaChunk)
		require.NoError(t, err)
	}

	assert.NotEmpty(t, aacFrames)
	for _, frame := range aacFrames {
		assert.NotEmpty(t, frame)
	}
}

func BenchmarkTranscoderProcessPCMU(b *testing.B) {
	transcoder := NewTranscoder(func(au []byte, pts time.Duration) {})
	defer transcoder.Close()

	pcmuChunk := make([]byte, 160)
	for i := range pcmuChunk {
		pcmuChunk[i] = 0xFF
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = transcoder.ProcessPCMU(pcmuChunk)
	}
}

func TestTranscoder_SeamlessPacketBoundaryInterpolation(t *testing.T) {
	tr := NewTranscoder(nil)
	defer tr.Close()

	// Feed two 1-byte chunks with distinct values and verify boundary sample is their exact midpoint.
	tr.appendResampledG711Locked([]byte{0xFF}, &ulawToPCM) // 0
	tr.appendResampledG711Locked([]byte{0x80}, &ulawToPCM) // large positive sample
	require.Len(t, tr.pcmBuf, 8)

	s0 := int16(uint16(tr.pcmBuf[2]) | uint16(tr.pcmBuf[3])<<8)
	mid := int16(uint16(tr.pcmBuf[4]) | uint16(tr.pcmBuf[5])<<8)
	s1 := int16(uint16(tr.pcmBuf[6]) | uint16(tr.pcmBuf[7])<<8)
	assert.Equal(t, int16((int32(s0)+int32(s1))/2), mid, "first upsampled sample of packet 2 must interpolate smoothly from last sample of packet 1")
}

func TestG711TranscodeInto_EmptySliceNoPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		TranscodePCMUToPCMAInto(nil, nil)
		TranscodePCMUToPCMAInto([]byte{}, []byte{})
		TranscodePCMAToPCMUInto(nil, nil)
		TranscodePCMAToPCMUInto([]byte{}, []byte{})
	})
}

func TestTranscoder_EmptyInputNoPanic(t *testing.T) {
	tr := NewTranscoder(nil)
	defer tr.Close()

	assert.NotPanics(t, func() {
		tr.appendResampledG711Locked(nil, &ulawToPCM)
		tr.appendResampledG711Locked([]byte{}, &alawToPCM)
		assert.NoError(t, tr.ProcessPCMU(nil))
		assert.NoError(t, tr.ProcessPCMA([]byte{}))
	})
	assert.Empty(t, tr.pcmBuf)
	assert.False(t, tr.hasPrev)
}

func BenchmarkG711TranscodeInto(b *testing.B) {
	src := make([]byte, 160)
	dst := make([]byte, 160)
	for i := range src {
		src[i] = byte(i)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	b.ResetTimer()
	for range b.N {
		TranscodePCMUToPCMAInto(dst, src)
	}
}
