package jt1078

import (
	"encoding/binary"
	"fmt"
)

type Header struct {
	Coder              uint8
	Index              uint16
	SIM                []byte
	Chl                uint8
	Frame              uint8
	Flag               uint8
	Timestamp          uint64
	LastIFrameInterval uint16
	LastFrameInterval  uint16
	Data               []byte
}

// bcdSim bcd解码
func BcdSIM(b []byte) string {
	s, size := "", len(b)
	for i, v := range b {
		if s == "" && (size-i) > 3 && b[i] == 0 {
			continue
		}
		s += fmt.Sprintf("%02X", v)
	}
	return s
}

func (h *Header) analyze(b []byte, pos int) (int, error) {
	blen := len(b)
	if blen < pos+4 {
		return 0, nil
	}
	code := binary.BigEndian.Uint32(b)
	if code != 0x30316364 {
		return 0, fmt.Errorf("rtp code.<%x>", code)
	}
	h.Coder = b[5] & 0x7f
	h.Index = binary.BigEndian.Uint16(b[6:])
	h.SIM = b[8:pos]
	h.Chl = b[pos]
	h.Flag = b[pos+1] & 0x0f
	h.Frame = (b[pos+1] >> 4) & 0x0f
	pos += 2
	if h.Frame < 0x04 { // 非透传数据
		if blen < pos+8 {
			return 0, nil
		}
		h.Timestamp = binary.BigEndian.Uint64(b[pos:])
		pos += 8
	}
	if h.Frame < 0x03 { // 视频帧时间处理
		if blen < pos+4 {
			return 0, nil
		}
		h.LastIFrameInterval = binary.BigEndian.Uint16(b[pos:])
		pos += 2
		h.LastFrameInterval = binary.BigEndian.Uint16(b[pos:])
		pos += 2
	}
	if blen < pos+2 {
		return 0, nil
	}
	dlen := int(binary.BigEndian.Uint16(b[pos:]))
	pos += 2
	dlen += pos
	if blen < dlen {
		return 0, nil
	}
	h.Data = b[pos:dlen]
	return dlen, nil
}

func (h *Header) Unmarshal(b []byte, ver *int) (int, error) {
	switch *ver {
	case 2016:
		return h.analyze(b, 14)
	case 2019:
		return h.analyze(b, 18)
	}
	n, err := h.analyze(b, 14)
	if err != nil || n == 0 {
		return n, err
	}
	if len(b) < n+4 {
		return 0, err
	}
	*ver = 2016
	code := binary.BigEndian.Uint32(b[n:])
	if code == 0x30316364 {
		return n, err
	}
	*ver = 2019
	return h.analyze(b, 18)
}

func (h *Header) Marshal(b []byte) []byte {
	blen := len(b)
	data := make([]byte, blen+40)
	data[0] = 0x30
	data[1] = 0x31
	data[2] = 0x63
	data[3] = 0x64
	data[4] = 0x81
	data[5] = h.Coder | (1 << 7)
	binary.BigEndian.PutUint16(data[6:], h.Index)
	copy(data[8:], h.SIM)
	pos := 18
	data[pos] = h.Chl
	data[pos+1] = h.Frame<<4 | (h.Flag & 0x0f)
	pos += 2
	if h.Frame < 0x04 { // 非透传数据
		binary.BigEndian.PutUint64(data[pos:], h.Timestamp)
		pos += 8
	}
	if h.Frame < 0x03 { // 视频帧时间处理
		binary.BigEndian.PutUint16(data[pos:], h.LastIFrameInterval)
		pos += 2
		binary.BigEndian.PutUint16(data[pos:], h.LastFrameInterval)
		pos += 2
	}
	binary.BigEndian.PutUint16(data[pos:], uint16(blen))
	pos += 2
	copy(data[pos:], b)
	return data[:pos+blen]
}
