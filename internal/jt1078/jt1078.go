package jt1078

import (
	"net"

	"github.com/AlexxIT/go2rtc/internal/api/ws"
	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/jt1078"
	"github.com/rs/zerolog"
)

var log zerolog.Logger
var conf struct {
	Mod struct {
		Listen []string `yaml:"listen" json:"listen"`
	} `yaml:"jt1078"`
}

func Init() {
	app.LoadConfig(&conf)

	log = app.GetLogger("jt1078")
	works := []string{"live", "replay", "voice"}
	for i, address := range conf.Mod.Listen {
		ln, err := net.Listen("tcp", address)
		if err != nil {
			log.Error().Err(err).Caller().Send()
			return
		}
		log.Info().Str("addr", address).Msgf("[jt1078] %s listen", works[i])
		go func(work string) {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}

				go func() {
					if err = handleTcp(conn, work); err != nil {
						log.Error().Err(err).Caller().Send()
					}
				}()
			}
		}(works[i])
	}
}

func handleTcp(netConn net.Conn, work string) error {
	prod := jt1078.NewProducer(netConn, work)
	if err := prod.Init(); err != nil {
		return err
	}
	stream, _ := streams.New(prod.Session)
	prod.SetRemoteAddr(prod.Session)
	stream.AddProducer(prod)
	if work == "voice" {
		ws.AddPCMProducer(prod.Session, prod.GetMedias()[0], prod)
	}
	log.Debug().Msgf("[jt1078] recive producer url=%s", prod.Session)
	defer func() {
		stream.RemoveProducer(prod)
		streams.Delete(prod.Session)
	}()

	return prod.Start()
}
