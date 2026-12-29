package gguf

import (
	"bytes"
	"encoding/binary"
	"testing"
)

type kv struct {
	key string
	val any
}

func header(kvs ...kv) []byte {
	var b bytes.Buffer
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) { put(uint64(len(s))); b.WriteString(s) }

	b.WriteString("GGUF")
	put(uint32(3))
	put(uint64(0))
	put(uint64(len(kvs)))
	for _, e := range kvs {
		str(e.key)
		switch v := e.val.(type) {
		case string:
			put(typeString)
			str(v)
		case uint32:
			put(typeUint32)
			put(v)
		case float32:
			put(typeFloat32)
			put(v)
		case []string:
			put(typeArray)
			put(typeString)
			put(uint64(len(v)))
			for _, s := range v {
				str(s)
			}
		case []uint32:
			put(typeArray)
			put(typeUint32)
			put(uint64(len(v)))
			put(v)
		case []bool:
			put(typeArray)
			put(typeBool)
			put(uint64(len(v)))
			put(v)
		default:
			panic("unsupported test value")
		}
	}
	return b.Bytes()
}

func llama8B() []kv {
	return []kv{
		{"general.architecture", "llama"},
		{"tokenizer.ggml.tokens", []string{"a", "bc", ""}},
		{"llama.rope.freq_base", float32(500000)},
		{"llama.block_count", uint32(32)},
		{"llama.embedding_length", uint32(4096)},
		{"llama.attention.head_count", uint32(32)},
		{"llama.attention.head_count_kv", uint32(8)},
	}
}

func TestKVCacheBytes(t *testing.T) {
	const mib = 1 << 20
	sliding := []kv{
		{"general.architecture", "g"},
		{"g.block_count", uint32(4)},
		{"g.embedding_length", uint32(1024)},
		{"g.attention.head_count", uint32(8)},
		{"g.attention.head_count_kv", uint32(1)},
		{"g.attention.key_length", uint32(512)},
		{"g.attention.value_length", uint32(512)},
		{"g.attention.key_length_swa", uint32(256)},
		{"g.attention.value_length_swa", uint32(256)},
		{"g.attention.sliding_window", uint32(512)},
		{"g.attention.sliding_window_pattern", []bool{true, false, true, false}},
		{"g.attention.shared_kv_layers", uint32(2)},
	}
	for _, tc := range []struct {
		name string
		kvs  []kv
		opts KVCacheOptions
		want uint64
	}{
		// 32 layers * 8 heads * (128+128) values * 8192 tokens * 2 bytes.
		{"f16", llama8B(), KVCacheOptions{NCtx: 8192, TypeK: "f16", TypeV: "f16"}, 1024 * mib},
		{"q8_0", llama8B(), KVCacheOptions{NCtx: 8192, TypeK: "q8_0", TypeV: "q8_0"}, 544 * mib},
		{"recurrent layers", []kv{
			{"general.architecture", "h"},
			{"h.block_count", uint32(3)},
			{"h.embedding_length", uint32(1024)},
			{"h.attention.head_count", uint32(8)},
			{"h.attention.head_count_kv", []uint32{0, 0, 8}},
		}, KVCacheOptions{NCtx: 1024}, 4 * mib},
		{"attention every 4th layer", append(llama8B(), kv{"llama.full_attention_interval", uint32(4)}),
			KVCacheOptions{NCtx: 8192}, 256 * mib},
		// Two layers own a cache: one sliding (512*4+512 = 2560 cells), one full.
		{"sliding window", sliding, KVCacheOptions{NCtx: 8192}, 2560*512*2 + 8192*1024*2},
		{"sliding window, one slot", sliding, KVCacheOptions{NCtx: 8192, Parallel: 1}, 1024*512*2 + 8192*1024*2},
		{"sliding window, full cache", sliding, KVCacheOptions{NCtx: 8192, SWAFull: true}, 8192*512*2 + 8192*1024*2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Read(bytes.NewReader(header(tc.kvs...)))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := m.KVCacheBytes(tc.opts)
			if !ok || got != tc.want {
				t.Fatalf("KVCacheBytes = %d, %v; want %d", got, ok, tc.want)
			}
		})
	}
}

func TestKVCacheBytesUnknown(t *testing.T) {
	m, err := Read(bytes.NewReader(header(llama8B()...)))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.KVCacheBytes(KVCacheOptions{NCtx: 4096, TypeK: "q3_x"}); ok {
		t.Fatal("unknown cache type must not produce an estimate")
	}
	m, err = Read(bytes.NewReader(header(kv{"general.architecture", "x"})))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.KVCacheBytes(KVCacheOptions{NCtx: 4096}); ok {
		t.Fatal("missing metadata must not produce an estimate")
	}
}

func TestReadRejectsBadFiles(t *testing.T) {
	valid := header(llama8B()...)
	hugeString := append(append([]byte{}, valid[:24]...), bytes.Repeat([]byte{0xff}, 8)...)
	for name, data := range map[string][]byte{
		"empty":       nil,
		"wrong magic": []byte("not a gguf file at all"),
		"truncated":   valid[:len(valid)-3],
		"huge string": hugeString,
	} {
		if _, err := Read(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
