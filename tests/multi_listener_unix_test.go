//go:build linux || darwin || freebsd

package tcplisten

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/roadrunner-server/tcplisten"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateListenersMixedTCPAndUnix(t *testing.T) {
	dir := socketTempDir(t)
	sockPath := filepath.Join(dir, "mixed.sock")
	listeners, err := tcplisten.CreateListenersWithOptions(
		[]string{"127.0.0.1:0", "unix://" + sockPath},
		&tcplisten.UnixSocketOptions{Mode: "0660"},
	)
	require.NoError(t, err)
	require.Len(t, listeners, 2)
	t.Cleanup(func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	})

	info, err := os.Lstat(sockPath)
	require.NoError(t, err)
	assert.Equal(t, os.ModeSocket|0o660, info.Mode())

	var wg sync.WaitGroup
	for _, ln := range listeners {
		wg.Go(func() {
			for {
				conn, errA := ln.Accept()
				if errA != nil {
					return
				}
				_, _ = conn.Write([]byte("ok"))
				_ = conn.Close()
			}
		})
	}

	dialer := net.Dialer{Timeout: time.Second}
	tcpConn, err := dialer.DialContext(t.Context(), "tcp", listeners[0].Addr().String())
	require.NoError(t, err)
	buf, err := io.ReadAll(tcpConn)
	require.NoError(t, err)
	assert.Equal(t, "ok", string(buf))
	require.NoError(t, tcpConn.Close())

	unixConn, err := dialer.DialContext(t.Context(), "unix", sockPath)
	require.NoError(t, err)
	buf, err = io.ReadAll(unixConn)
	require.NoError(t, err)
	assert.Equal(t, "ok", string(buf))
	require.NoError(t, unixConn.Close())

	for _, ln := range listeners {
		require.NoError(t, ln.Close())
	}
	wg.Wait()
}
