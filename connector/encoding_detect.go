package connector

func DetectEncoding(b []byte) string {
	utf8Count := 0
	sjisCount := 0

	for i := 0; i < len(b)-1; i++ {
		c := b[i]

		// UTF-8 の先頭バイトっぽいもの
		if c >= 0xC2 && c <= 0xF4 {
			utf8Count++
		}

		// Shift_JIS の先頭バイトっぽいもの
		if (c >= 0x81 && c <= 0x9F) || (c >= 0xE0 && c <= 0xFC) {
			sjisCount++
		}
	}

	if utf8Count > sjisCount {
		return "utf8"
	}
	if sjisCount > utf8Count {
		return "sjis"
	}
	return "utf8" // 判定不能なら UTF-8 に寄せる
}
