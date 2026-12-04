package stress

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestLiveBehaviorIDs — ID пакетов живого поведения (26.3/777):
// keepalive play + структура чата + big-endian кодирование.
func TestLiveBehaviorIDs(t *testing.T) {
	// play keepalive подтверждён документацией 26.3: cb=0x2D, sb=0x1C
	cb, sb, ok := keepaliveIDs(777)
	if !ok || cb != 0x2D || sb != 0x1C {
		t.Fatalf("keepalive 777: cb=%#x sb=%#x ok=%v", cb, sb, ok)
	}

	// chat payload: string + ts(8) + salt(8) + bool(0) + offset(varint) + bitset(3) + ck(1)
	b := chatPayload("hi")
	if len(b) != 1+2+8+8+1+1+3+1 {
		t.Fatalf("chatPayload size = %d", len(b))
	}
	if b[0] != 2 || b[1] != 'h' || b[2] != 'i' {
		t.Fatalf("chat message field wrong: %v", b[:3])
	}
	if b[19] != 0 { // message(3)+ts(8)+salt(8): bool «нет подписи»
		t.Fatalf("chat signature flag must be 0, got %d", b[19])
	}

	// big-endian double/float — как в Java
	f := mcF64(nil, 1.5)
	if got := math.Float64frombits(binary.BigEndian.Uint64(f)); got != 1.5 {
		t.Fatalf("mcF64 roundtrip: %v", got)
	}
	g := mcF32(nil, -2.25)
	if got := math.Float32frombits(binary.BigEndian.Uint32(g)); got != -2.25 {
		t.Fatalf("mcF32 roundtrip: %v", got)
	}

	// фразы спама непустые
	if p := randomChatPhrase(); p == "" {
		t.Fatal("empty chat phrase")
	}
}

// TestExtractDisconnectReason — разбор причины отказа сервера
// (JSON-компонент и голый текст) для подсказки в мониторинге.
func TestExtractDisconnectReason(t *testing.T) {
	// JSON-компонент: varint(длина) + {"text":"..."}
	jsonText := `{"text":"Outdated client! Please use 1.20.4"}`
	p := appendVarint(nil, int32(len(jsonText)))
	p = append(p, []byte(jsonText)...)
	if got := extractDisconnectReason(p); got != "Outdated client! Please use 1.20.4" {
		t.Fatalf("json component: got %q", got)
	}

	// компонент с extra
	withExtra := `{"text":"Кик: ","extra":[{"text":"нет прав"}]}`
	p = appendVarint(nil, int32(len(withExtra)))
	p = append(p, []byte(withExtra)...)
	if got := extractDisconnectReason(p); got != "Кик: нет прав" {
		t.Fatalf("extra component: got %q", got)
	}

	// голая строка (quoted)
	plain := `"Бан на сервере"`
	p = appendVarint(nil, int32(len(plain)))
	p = append(p, []byte(plain)...)
	if got := extractDisconnectReason(p); got != "Бан на сервере" {
		t.Fatalf("plain string: got %q", got)
	}

	// битый payload — не паникуем
	if got := extractDisconnectReason([]byte{0x7f}); got != "?" {
		t.Fatalf("broken payload: got %q", got)
	}
}
