package media

var (
	ulawTable = decodeTable(ulawDecode)
	alawTable = decodeTable(alawDecode)
)

func decodeTable(f func(byte) int16) [256]int16 {
	var t [256]int16
	for i := range t {
		t[i] = f(byte(i))
	}

	return t
}

func ulawEncode(s int16) byte {
	const bias, clip = 0x84, 32635

	x, sign := int(s), 0
	if x < 0 {
		x, sign = -x, 0x80
	}

	x = min(x, clip) + bias

	exp := 7
	for mask := 0x4000; x&mask == 0 && exp > 0; mask >>= 1 {
		exp--
	}

	return ^byte(sign | exp<<4 | (x>>(exp+3))&0x0F)
}

func ulawDecode(u byte) int16 {
	u = ^u
	t := (int(u&0x0F)<<3 + 0x84) << ((u & 0x70) >> 4)

	if u&0x80 != 0 {
		return int16(0x84 - t)
	}

	return int16(t - 0x84)
}

func alawEncode(s int16) byte {
	x, mask := int(s)>>3, 0xD5
	if x < 0 {
		x, mask = -x-1, 0x55
	}

	seg := 0
	for end := 0x1F; seg < 8 && x > end; end = end<<1 | 1 {
		seg++
	}

	if seg >= 8 {
		return byte(0x7F ^ mask)
	}

	shift := max(seg, 1)

	return byte((seg<<4 | (x>>shift)&0x0F) ^ mask)
}

func alawDecode(a byte) int16 {
	a ^= 0x55
	t := int(a&0x0F) << 4

	switch seg := int(a&0x70) >> 4; seg {
	case 0:
		t += 8
	case 1:
		t += 0x108
	default:
		t = (t + 0x108) << (seg - 1)
	}

	if a&0x80 != 0 {
		return int16(t)
	}

	return int16(-t)
}
