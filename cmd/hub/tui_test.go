package main

import "testing"

func resetInput() {
	inData = nil
	lastWasCR = false
}

// TestParseSGRM — события мыши: клик, наведение, колесо, отпускание.
func TestParseSGR(t *testing.T) {
	// клик левой кнопкой в (5,12)
	ev := parseSGR("0;5;12", true)
	if ev.kind != "click" || ev.x != 5 || ev.y != 12 {
		t.Fatalf("click: got %+v", ev)
	}
	// наведение: движение без кнопки (32+3=35)
	ev = parseSGR("35;10;20", true)
	if ev.kind != "hover" || ev.x != 10 || ev.y != 20 {
		t.Fatalf("hover: got %+v", ev)
	}
	// колесо вверх (64) и вниз (65)
	if ev := parseSGR("64;1;1", true); ev.kind != "wheel" || ev.wheel != -1 {
		t.Fatalf("wheel up: got %+v", ev)
	}
	if ev := parseSGR("65;1;1", true); ev.kind != "wheel" || ev.wheel != 1 {
		t.Fatalf("wheel down: got %+v", ev)
	}
	// отпускание кнопки ('m') — не используется
	if ev := parseSGR("0;5;12", false); ev.kind != "ignore" {
		t.Fatalf("release: got %+v", ev)
	}
	// правая кнопка (2) — не используется
	if ev := parseSGR("2;5;12", true); ev.kind != "ignore" {
		t.Fatalf("right button: got %+v", ev)
	}
	// битый ввод
	if ev := parseSGR("abc", true); ev.kind != "ignore" {
		t.Fatalf("garbage: got %+v", ev)
	}
}

// TestParseEscMouse — разбор полной escape-последовательности мыши.
func TestParseEscMouse(t *testing.T) {
	data := []byte("\x1b[<0;5;12M")
	ev, used, ok := parseEsc(data)
	if !ok || used != len(data) {
		t.Fatalf("complete: ok=%v used=%d", ok, used)
	}
	if ev.kind != "click" || ev.x != 5 || ev.y != 12 {
		t.Fatalf("click: got %+v", ev)
	}
	// неполная последовательность — ждём байты
	if _, _, ok := parseEsc([]byte("\x1b[<0;5;")); ok {
		t.Fatal("incomplete sequence reported complete")
	}
	// наведение как ESC-последовательность
	ev, used, ok = parseEsc([]byte("\x1b[<35;7;9M"))
	if !ok || ev.kind != "hover" || ev.x != 7 || ev.y != 9 {
		t.Fatalf("hover esc: ok=%v ev=%+v used=%d", ok, ev, used)
	}
	// ответ позиции курсора ESC[<row>;<col>R
	ev, _, ok = parseEsc([]byte("\x1b[24;80R"))
	if !ok || ev.kind != "pos" || ev.pos != 24 {
		t.Fatalf("pos: ok=%v ev=%+v", ok, ev)
	}
}

// TestLineInput — строки: Enter, CRLF, UTF-8, backspace.
func TestLineInput(t *testing.T) {
	resetInput()
	feedInput([]byte("да\r\nb\n")) // CRLF: одна строка; \n после \r игнорируется; дальше LF-строка
	if ev, _ := readEvent(); ev.kind != "char" || ev.r != 'д' {
		t.Fatalf("first char: %+v", ev)
	}
	if ev, _ := readEvent(); ev.kind != "char" || ev.r != 'а' {
		t.Fatalf("second char: %+v", ev)
	}
	if ev, _ := readEvent(); ev.kind != "enter" {
		t.Fatalf("enter after CR: %+v", ev)
	}
	// \n после \r игнорируется; 'b' — новая строка
	if ev, _ := readEvent(); ev.kind != "char" || ev.r != 'b' {
		t.Fatalf("char after CRLF: %+v", ev)
	}
	if ev, _ := readEvent(); ev.kind != "enter" {
		t.Fatalf("plain LF enter: %+v", ev)
	}

	resetInput()
	feedInput([]byte{0x7f}) // backspace
	if ev, _ := readEvent(); ev.kind != "bs" {
		t.Fatalf("backspace: %+v", ev)
	}
}

// TestClickReturnsHotspotID — клик по строке эквивалентен вводу с клавиатуры.
func TestClickReturnsHotspotID(t *testing.T) {
	resetInput()
	hots = []hotSpot{{row: 10, x1: 1, x2: 100, id: "7"}}
	// наведение подсвечивает, клик возвращает id
	feedInput([]byte("\x1b[<35;5;10M"))
	ev, _ := readEvent()
	if ev.kind != "hover" {
		t.Fatalf("hover: %+v", ev)
	}
	if hs := hit(ev.x, ev.y); hs == nil || hs.id != "7" {
		t.Fatalf("hit: %+v", hs)
	}
	feedInput([]byte("\x1b[<0;5;10M"))
	ev, _ = readEvent()
	if ev.kind != "click" {
		t.Fatalf("click: %+v", ev)
	}
	if hs := hit(ev.x, ev.y); hs == nil || hs.id != "7" {
		t.Fatalf("click hit: %+v", hs)
	}
	// мимо строки — нет попадания
	if hs := hit(5, 11); hs != nil {
		t.Fatalf("false positive hit: %+v", hs)
	}
}
