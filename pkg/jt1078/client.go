package jt1078

import (
	"net"

	"github.com/AlexxIT/go2rtc/pkg/core"
)

func NewClient(conn net.Conn) *Producer {
	prod := &Producer{
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: "rtcp",
			Source:     "jt1078",
			RemoteAddr: conn.RemoteAddr().String(),
		},
		conn:        conn,
		tsPrecision: 1,
	}
	// 等待i帧和音频帧
	prod.Connection.Medias = make([]*core.Media, 1)
	return prod
}
