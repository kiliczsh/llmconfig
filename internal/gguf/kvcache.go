package gguf

import "strings"

const (
	// llama-server uses four slots when --parallel is not given.
	autoSlots = 4
	// llama.cpp's default --ubatch-size.
	defaultUBatch = 512
	// llama.cpp pads the sliding-window cache to this many cells.
	swaPadding = 256
	// No released model comes close; guards against corrupt headers.
	maxLayers = 4096
)

// KVCacheOptions mirrors the llama.cpp settings that determine KV cache size.
type KVCacheOptions struct {
	NCtx     int
	NUBatch  int // 0 = llama.cpp default
	Parallel int // 0 = llama-server's automatic slot count
	TypeK    string
	TypeV    string
	SWAFull  bool
}

// KVCacheBytes estimates the KV cache size for a model. ok is false when the
// header lacks the needed values or a cache type is unknown.
//
// Sliding-window attention is only accounted for when the header lists it per
// layer. Otherwise every layer is assumed to cache the full context, which
// makes the estimate an upper bound.
func (m *Metadata) KVCacheBytes(opts KVCacheOptions) (bytes uint64, ok bool) {
	arch := m.strings["general.architecture"]
	layers := m.ints[arch+".block_count"]
	typeK, okK := bytesPerElement(opts.TypeK)
	typeV, okV := bytesPerElement(opts.TypeV)
	ctx := int64(opts.NCtx)
	if ctx <= 0 {
		ctx = m.ints[arch+".context_length"]
	}
	if arch == "" || layers <= 0 || layers > maxLayers || ctx <= 0 || !okK || !okV {
		return 0, false
	}

	attn := arch + ".attention."
	// Trailing layers that reuse an earlier layer's cache allocate none.
	owned := layers - m.ints[attn+"shared_kv_layers"]

	// Hybrid models such as Qwen 3.5 use attention only on every n-th layer; the
	// others are recurrent and keep a small fixed-size state.
	interval := m.ints[arch+".full_attention_interval"]

	var total float64
	for i := int64(0); i < owned; i++ {
		if interval > 0 && (i+1)%interval != 0 {
			continue
		}
		heads, haveHeads := m.perLayer(attn+"head_count", i)
		kvHeads, haveKV := m.perLayer(attn+"head_count_kv", i)
		if !haveKV {
			kvHeads, haveKV = heads, haveHeads
		}
		if !haveKV {
			return 0, false
		}
		if kvHeads == 0 {
			continue // recurrent layer: no attention cache
		}

		var headSize int64
		if heads > 0 {
			headSize = m.ints[arch+".embedding_length"] / heads
		}
		keyLen := m.intOr(attn+"key_length", headSize)
		valueLen := m.intOr(attn+"value_length", headSize)
		cells := ctx
		if m.isSlidingWindow(attn, i) {
			keyLen = m.intOr(attn+"key_length_swa", keyLen)
			valueLen = m.intOr(attn+"value_length_swa", valueLen)
			if !opts.SWAFull {
				cells = swaCells(ctx, m.ints[attn+"sliding_window"], opts)
			}
		}
		if keyLen <= 0 || valueLen <= 0 {
			return 0, false
		}
		total += float64(cells) * float64(kvHeads) * (float64(keyLen)*typeK + float64(valueLen)*typeV)
	}
	return uint64(total), true
}

func (m *Metadata) isSlidingWindow(attn string, layer int64) bool {
	pattern := m.arrays[attn+"sliding_window_pattern"]
	return m.ints[attn+"sliding_window"] > 0 && layer < int64(len(pattern)) && pattern[layer] != 0
}

func swaCells(ctx, window int64, opts KVCacheOptions) int64 {
	slots, ubatch := int64(opts.Parallel), int64(opts.NUBatch)
	if slots <= 0 {
		slots = autoSlots
	}
	if ubatch <= 0 {
		ubatch = defaultUBatch
	}
	cells := min(ctx, window*slots+ubatch)
	return (cells + swaPadding - 1) / swaPadding * swaPadding
}

// perLayer returns a value stored either once for the model or per layer.
func (m *Metadata) perLayer(key string, layer int64) (int64, bool) {
	if values, ok := m.arrays[key]; ok {
		if layer >= int64(len(values)) {
			return 0, false
		}
		return values[layer], true
	}
	v, ok := m.ints[key]
	return v, ok
}

func (m *Metadata) intOr(key string, fallback int64) int64 {
	if v, ok := m.ints[key]; ok {
		return v
	}
	return fallback
}

// bytesPerElement returns the storage cost of a ggml type, including the
// per-block scales of quantized types.
func bytesPerElement(typ string) (float64, bool) {
	switch strings.ToLower(typ) {
	case "f32":
		return 4, true
	case "", "f16", "bf16":
		return 2, true
	case "q8_0":
		return 34.0 / 32, true
	case "q5_1":
		return 24.0 / 32, true
	case "q5_0":
		return 22.0 / 32, true
	case "q4_1":
		return 20.0 / 32, true
	case "q4_0", "iq4_nl":
		return 18.0 / 32, true
	default:
		return 0, false
	}
}
