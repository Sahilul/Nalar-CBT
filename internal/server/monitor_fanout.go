package server

import (
	"context"

	"github.com/redis/go-redis/v9"

	"nalar/internal/monitor"
)

// redisPublisher membungkus klien Redis agar cocok dengan monitor.Publisher.
type redisPublisher struct {
	rdb *redis.Client
}

// Publish mengirim pesan ke kanal Redis.
func (p redisPublisher) Publish(ctx context.Context, channel string, message any) error {
	return p.rdb.Publish(ctx, channel, message).Err()
}

// startMonitorFanout berlangganan kanal Redis monitor dan meneruskan pesan
// dari node lain ke klien WebSocket lokal (F6S.3). Bila Redis tidak tersedia,
// fan-out dilewati dan hub tetap bekerja untuk satu node.
func (a *App) startMonitorFanout(ctx context.Context) {
	if a.rdb == nil || a.hub == nil {
		return
	}
	sub := a.rdb.Subscribe(ctx, monitor.ChannelMonitor)
	go func() {
		defer func() { _ = sub.Close() }()
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				a.deliverMonitor(msg.Payload)
			}
		}
	}()
}

// deliverMonitor meneruskan satu pesan Redis ke klien lokal. Panic di sini
// dicatat saja: goroutine ini tanpa recover akan mematikan seluruh server.
func (a *App) deliverMonitor(payload string) {
	defer func() {
		if r := recover(); r != nil {
			a.log.Error("fan-out monitor panic", "err", r)
		}
	}()
	a.hub.DeliverLocal([]byte(payload))
}
