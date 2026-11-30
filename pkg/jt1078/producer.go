package jt1078

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/aac"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/pion/rtp"
	"github.com/zaf/g711"
)

type Producer struct {
	core.Connection
	conn        net.Conn
	tsPrecision int64
	video       *core.Receiver
	audio       *core.Receiver
	buf         bytes.Buffer
	version     int
	hdr         Header
	Session     string
	hasVideo    bool
}

func NewProducer(conn net.Conn, sm string) *Producer {
	prod := &Producer{
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: "1078",
			Source:     sm,
			RemoteAddr: conn.RemoteAddr().String(),
		},
		conn:        conn,
		tsPrecision: 1,
	}
	prod.hasVideo = sm != "voice"
	// 等待i帧和音频帧
	prod.Connection.Medias = make([]*core.Media, 1)
	return prod
}

func (c *Producer) GetTrack(media *core.Media, codec *core.Codec) (*core.Receiver, error) {
	receiver, err := c.Connection.GetTrack(media, codec)
	if media.Kind == core.KindVideo {
		c.video = receiver
	} else {
		c.audio = receiver
	}
	return receiver, err
}

type Frame struct {
	Type    uint16
	Channel uint16
	Ts      int64
	Data    []byte
	Coder   uint8
}

func DecodeFrame(b []byte) *core.Codec {
	nalus := bytes.Split(b, []byte{0x00, 0x00, 0x00, 0x01})
	b264 := (b[0] & 0xf0) == 0x60
	var sps, pps, vps []byte
	for i := range nalus {
		if b264 {
			switch nalus[i][0] & 0x1F {
			case h264.NALUTypeSPS:
				sps = nalus[i]
			case h264.NALUTypePPS:
				pps = nalus[i]
				if len(pps) > 20 {
					pps = bytes.Split(pps, []byte{0x00, 0x00, 0x01})[0]
				}
			}
		} else {
			switch (nalus[i][0] & 0x7E) >> 1 {
			case h265.NALUTypeSPS:
				sps = nalus[i]
			case h265.NALUTypePPS:
				pps = nalus[i]
			case h265.NALUTypeVPS:
				vps = nalus[i]
			}
		}
	}
	var codec *core.Codec
	if b264 {
		codec = h264.ConfigToCodec(h264.EncodeConfig(sps, pps))
	} else {
		codec = h265.ConfigToCodec(h265.EncodeConfig(vps, sps, pps))
	}
	return codec
}

func (p *Producer) readFrame() (*Frame, error) {
	var frame Frame
	for {
		var h Header
		n, err := h.Unmarshal(p.buf.Bytes(), &p.version)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			if p.Session == "" {
				p.Session = fmt.Sprintf("_%s_%d", BcdSIM(h.SIM), h.Chl)
			}
			p.buf.Next(n)
			frame.Data = append(frame.Data, h.Data...)
			if h.Flag == 0 || h.Flag == 2 {
				frame.Coder = h.Coder
				frame.Channel = uint16(h.Chl)
				frame.Ts = int64(h.Timestamp) / p.tsPrecision
				frame.Type = uint16(h.Frame + 1)
				if p.hdr.Coder == 0 {
					p.hdr = h
				}
				// fmt.Printf("%d, %d\n", frame.Type, frame.Ts)
				return &frame, nil
			}
			continue
		}
		var buf [2048]byte
		p.conn.SetDeadline(time.Now().Add(5 * time.Second))
		n, err = p.conn.Read(buf[:])
		if err != nil {
			return nil, err
		}
		p.Recv += n
		p.buf.Write(buf[:n])
	}
}

func (p *Producer) WritePCM(pcm []byte) error {
	h := p.hdr
	switch h.Coder {
	case 6:
		pcm = g711.EncodeAlaw(pcm)
	case 7:
		pcm = g711.EncodeUlaw(pcm)
	}
	h.Timestamp = uint64(time.Now().UnixMilli())
	b := h.Marshal(pcm)
	_, err := p.conn.Write(b)
	return err
}

func (p *Producer) Init() error {
	for {
		frame, err := p.readFrame()
		if err != nil {
			return err
		}
		if frame.Type == 0x04 {
			if p.hasVideo && p.Connection.Medias[0] == nil {
				continue
			}
			codec := &core.Codec{
				ClockRate:   8000,
				Channels:    1,
				PayloadType: core.PayloadTypeRAW,
			}
			switch frame.Coder {
			case 6:
				codec.Name = core.CodecPCMA
			case 7:
				codec.Name = core.CodecPCMU
			case 19:
				data := aac.EncodeConfig(2, 44100, 1, true)
				codec = aac.ConfigToCodec(data)
			}
			if codec.Name != "" {
				p.Connection.Medias = append(p.Connection.Medias, &core.Media{
					Kind:      core.KindAudio,
					Direction: core.DirectionRecvonly,
					Codecs:    []*core.Codec{codec},
				})
			}
			break
		} else if frame.Type == 0x01 && p.Connection.Medias[0] == nil {
			p.Connection.Medias[0] = &core.Media{
				Kind:      core.KindVideo,
				Direction: core.DirectionRecvonly,
				Codecs:    []*core.Codec{DecodeFrame(frame.Data[4:])},
			}
			if frame.Ts > 1000000000000000 {
				p.tsPrecision = 1000
			}
		}
	}
	p.Session = p.Source + p.Session
	return nil
}

// TimeToRTP convert time in milliseconds to RTP time
func TimeToRTP(timeMS, clockRate uint32) uint32 {
	// for clockRates 90000, 16000, 8000, etc. - we can use:
	//     return timeMS * (clockRate / 1000)
	// but for clockRates 44100, 22050, 11025 - we should use:
	return uint32(uint64(timeMS) * uint64(clockRate) / 1000)
}

func (p *Producer) run() error {
	ts0, lsts := int64(0), int64(0)
	sequencer := rtp.NewRandomSequencer()
	for {
		frame, err := p.readFrame()
		if err != nil {
			return err
		}
		if frame == nil {
			continue
		}
		if len(p.Receivers) < 1 {
			// TODO close，信令主动关闭
			continue
		}
		if ts0 == 0 {
			if p.hasVideo && frame.Type != 1 {
				continue
			}
			ts0 = frame.Ts
			lsts = frame.Ts
		}
		msec := frame.Ts - lsts //
		if msec > 1000 {
			ts0 -= (msec - 20)
		}
		lsts = frame.Ts
		ts := uint32(frame.Ts - ts0)
		pkt := &rtp.Packet{}
		pkt.SequenceNumber = sequencer.NextSequenceNumber()
		if frame.Type == 4 {
			if p.audio != nil {
				pkt.Payload = frame.Data
				pkt.Timestamp = TimeToRTP(ts, p.audio.Codec.ClockRate) + 10000
				p.audio.WriteRTP(pkt)
			}
			continue
		}
		if frame.Type == 1 {
			pos := bytes.LastIndex(frame.Data, []byte{0x00, 0x00, 0x01})
			pkt.Payload = frame.Data[pos-1:]
		} else {
			pkt.Payload = frame.Data
		}
		binary.BigEndian.PutUint32(pkt.Payload, uint32(len(pkt.Payload)-4))
		pkt.Timestamp = TimeToRTP(ts, p.video.Codec.ClockRate) + 10000
		p.video.WriteRTP(pkt)
	}
}

func (p *Producer) Start() error {
	return p.run()
}

func (p *Producer) Stop() error {
	return p.conn.Close()
}
