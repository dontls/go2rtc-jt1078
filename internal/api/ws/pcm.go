package ws

import (
	"net/http"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/gorilla/websocket"
	"github.com/pion/rtp"
	"github.com/zaf/g711"
)

type PCMMessage struct {
	Session string `json:"ss"`
	Data    []byte `json:"data"`
}

type IClient interface {
	WritePCM([]byte) error
}

type PCMProducer struct {
	Conn IClient // 设备tcp
	core.Connection
}

type PCMConsumer struct {
	*PCMProducer
	ws *websocket.Conn
}

var mProducers = make(map[string]*PCMProducer)

func AddPCMProducer(ss string, medias *core.Media, c IClient) {
	mProducers[ss] = &PCMProducer{
		Conn: c,
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: "PCM",
			Medias: []*core.Media{
				{
					Kind:      core.KindAudio,
					Direction: core.DirectionSendonly,
					Codecs:    medias.Codecs,
				},
			},
		},
	}
}

func (c *PCMConsumer) GetMedias() []*core.Media {
	return c.Medias
}

func (c *PCMConsumer) AddTrack(media *core.Media, codec *core.Codec, track *core.Receiver) error {
	sender := core.NewSender(media, track.Codec)
	switch codec.Name {
	case core.CodecPCMA:
		sender.Handler = func(pkt *rtp.Packet) {
			c.ws.WriteMessage(websocket.BinaryMessage, g711.DecodeAlaw(pkt.Payload))
		}
	case core.CodecPCMU:
		sender.Handler = func(pkt *rtp.Packet) {
			c.ws.WriteMessage(websocket.BinaryMessage, g711.DecodeUlaw(pkt.Payload))
		}
	default:
		sender.Handler = func(pkt *rtp.Packet) {
			c.ws.WriteMessage(websocket.BinaryMessage, pkt.Payload)
		}
	}
	sender.HandleRTP(track)
	c.Senders = append(c.Senders, sender)
	return nil
}

// Deprecated: rename to Close()
func (c *PCMConsumer) Stop() error {
	c.Connection.Stop()
	return nil
}

func apiWsVoice(w http.ResponseWriter, r *http.Request) {
	ws, err := wsUp.Upgrade(w, r, nil)
	if err != nil {
		origin := r.Header.Get("Origin")
		log.Error().Err(err).Caller().Msgf("host=%s origin=%s", r.Host, origin)
		return
	}
	defer ws.Close()

	// Read initial message with session ID
	var msg PCMMessage
	if err = ws.ReadJSON(&msg); err != nil {
		return
	}
	p, ok := mProducers[msg.Session]
	if !ok {
		return
	}
	s := streams.Get(msg.Session)
	if s == nil {
		return
	}
	m := &PCMConsumer{PCMProducer: p, ws: ws}
	err = s.AddConsumer(m)
	log.Trace().Msgf("[ws] host=%s ss=%s %v", r.Host, msg.Session, err)
	defer s.RemoveConsumer(m)

	// Read binary PCM data
	for {
		_, b, err := ws.ReadMessage()
		if err != nil {
			break
		}
		// Send PCM data to device
		if err = m.Conn.WritePCM(b); err != nil {
			log.Error().Err(err).Caller().Send()
			break
		}
	}
	log.Trace().Msgf("[ws] cloed host=%s ss=%s %v", r.Host, msg.Session, err)
}
