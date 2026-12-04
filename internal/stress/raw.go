package stress

import (
	"context"
	"math/rand"
	"net"
	"strconv"
	"sync"
	"time"
)

// TcpConnect — массовое открытие TCP-соединений (с удержанием — исчерпание портов).
func TcpConnect(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 100
	}
	hold := time.Duration(p.ExtraInt("hold_ms", 2000)) * time.Millisecond
	lim := newLimiter(ctx, p.RPS)

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fails := 0
			for ctx.Err() == nil {
				if !lim.wait() {
					return
				}
				conn, err := dialTCP(ctx, t.Host, t.Port)
				if err != nil {
					s.RecordErr(err)
					if !backoffSleep(ctx, &fails) {
						return
					}
					continue
				}
				resetBackoff(&fails)
				s.Requests.Add(1)
				s.Active.Add(1)
				if hold > 0 {
					// держим соединение
					sleepOrDone(ctx, hold)
				}
				conn.Close()
				s.Active.Add(-1)
			}
		}()
	}
	wg.Wait()
}

// TcpPayload — открытие соединения и поток данных (нагрузка на обработку трафика).
func TcpPayload(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 50
	}
	chunkSize := p.ExtraInt("size", 16384)
	if chunkSize <= 0 {
		chunkSize = 16384
	}
	if chunkSize > 65536 {
		chunkSize = 65536
	}
	lim := newLimiter(ctx, p.RPS)

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			chunk := make([]byte, chunkSize)
			rand.Read(chunk)
			fails := 0
			for ctx.Err() == nil {
				if !lim.wait() {
					return
				}
				conn, err := dialTCP(ctx, t.Host, t.Port)
				if err != nil {
					s.RecordErr(err)
					if !backoffSleep(ctx, &fails) {
						return
					}
					continue
				}
				resetBackoff(&fails)
				s.Requests.Add(1)
				s.Active.Add(1)
				// пишем, пока не ошибка или отмена
				for ctx.Err() == nil {
					conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
					n, err := conn.Write(chunk)
					s.Bytes.Add(int64(n))
					if err != nil {
						s.RecordErr(err)
						break
					}
				}
				conn.Close()
				s.Active.Add(-1)
			}
		}()
	}
	wg.Wait()
}

// UdpFlood — поток UDP-датаграмм.
func UdpFlood(ctx context.Context, t Target, p Params, s *Stats) {
	threads := p.Threads
	if threads <= 0 {
		threads = 20
	}
	size := p.ExtraInt("size", 4096)
	if size <= 0 {
		size = 64
	}
	if size > 65507 {
		size = 65507
	}
	lim := newLimiter(ctx, p.RPS)

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := net.Dial("udp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port)))
			if err != nil {
				s.RecordErr(err)
				return
			}
			defer conn.Close()
			s.Active.Add(1)
			defer s.Active.Add(-1)
			payload := make([]byte, size)
			rand.Read(payload)
			fails := 0
			for ctx.Err() == nil {
				if !lim.wait() {
					return
				}
				conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
				n, err := conn.Write(payload)
				s.Requests.Add(1)
				s.Bytes.Add(int64(n))
				if err != nil {
					s.RecordErr(err)
					if !backoffSleep(ctx, &fails) {
						return
					}
					continue
				}
				resetBackoff(&fails)
			}
		}()
	}
	wg.Wait()
}
