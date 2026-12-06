//go:build linux || darwin || freebsd || windows

package tcplisten

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/roadrunner-server/tcplisten"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateAddresses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		addrs []string
		valid bool
	}{
		{name: "empty_slice", addrs: nil, valid: false},
		{name: "zero_len_slice", addrs: []string{}, valid: false},
		{name: "empty_element", addrs: []string{"127.0.0.1:8080", ""}, valid: false},
		{name: "single_tcp", addrs: []string{"127.0.0.1:8080"}, valid: true},
		{name: "distinct_ports", addrs: []string{"127.0.0.1:8080", "[::1]:8080"}, valid: true},
		{name: "multiple_ephemeral", addrs: []string{"127.0.0.1:0", "127.0.0.1:0", "[::1]:0"}, valid: true},
		{name: "exact_duplicate", addrs: []string{"127.0.0.1:8080", "127.0.0.1:8080"}, valid: false},
		{name: "tcp_prefix_duplicate", addrs: []string{"127.0.0.1:8080", "tcp://127.0.0.1:8080"}, valid: false},
		{name: "ipv6_canonical_duplicate", addrs: []string{"[::1]:8080", "[0:0:0:0:0:0:0:1]:8080"}, valid: false},
		{name: "unix_duplicate", addrs: []string{"unix:///tmp/a.sock", "unix:///tmp/a.sock"}, valid: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tcplisten.ValidateAddresses(tc.addrs)
			if tc.valid {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestUnixSocketOptionsValidateAddresses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options *tcplisten.UnixSocketOptions
		addrs   []string
		valid   bool
	}{
		{name: "nil_options", options: nil, addrs: []string{"127.0.0.1:0"}, valid: true},
		{name: "multiple_unix", options: &tcplisten.UnixSocketOptions{Mode: "0660"}, addrs: []string{"unix:///tmp/a.sock", "unix:///tmp/b.sock"}, valid: runtime.GOOS != "windows"},
		{name: "mixed_tcp_and_unix", options: &tcplisten.UnixSocketOptions{Mode: "0660", UID: new(0)}, addrs: []string{"127.0.0.1:0", "unix:///tmp/a.sock"}, valid: runtime.GOOS != "windows"},
		{name: "tcp_only_rejected", options: &tcplisten.UnixSocketOptions{Mode: "0660"}, addrs: []string{"127.0.0.1:0", "[::1]:0"}, valid: false},
		{name: "empty_rejected", options: &tcplisten.UnixSocketOptions{}, addrs: nil, valid: false},
		{name: "abstract_rejected", options: &tcplisten.UnixSocketOptions{}, addrs: []string{"unix:///tmp/a.sock", "unix://@abs"}, valid: runtime.GOOS != "linux" && runtime.GOOS != "windows"},
		{name: "invalid_mode", options: &tcplisten.UnixSocketOptions{Mode: "9999"}, addrs: []string{"unix:///tmp/a.sock"}, valid: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.options.ValidateAddresses(tc.addrs)
			if tc.valid {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestCreateListenersMultiTCPAndDualStack(t *testing.T) {
	addrs := []string{"127.0.0.1:0", "127.0.0.1:0"}
	if ln6, err := new(net.ListenConfig).Listen(t.Context(), "tcp6", "[::1]:0"); err == nil {
		_ = ln6.Close()
		addrs = append(addrs, "[::1]:0")
	}

	listeners, err := tcplisten.CreateListeners(addrs)
	require.NoError(t, err)
	require.Len(t, listeners, len(addrs))
	t.Cleanup(func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	})

	var wg sync.WaitGroup
	for _, ln := range listeners {
		wg.Go(func() {
			for {
				conn, errA := ln.Accept()
				if errA != nil {
					return
				}
				_, _ = io.Copy(conn, conn)
				_ = conn.Close()
			}
		})
	}

	dialer := net.Dialer{Timeout: time.Second}
	for i, ln := range listeners {
		conn, errD := dialer.DialContext(t.Context(), "tcp", ln.Addr().String())
		require.NoError(t, errD)
		msg := fmt.Sprintf("ping-%d", i)
		_, errW := conn.Write([]byte(msg))
		require.NoError(t, errW)
		require.NoError(t, conn.(*net.TCPConn).CloseWrite())
		got, errR := io.ReadAll(conn)
		require.NoError(t, errR)
		assert.Equal(t, msg, string(got))
		require.NoError(t, conn.Close())
	}

	for _, ln := range listeners {
		require.NoError(t, ln.Close())
	}
	wg.Wait()
}

func TestCreateListenersMixedTCPAndUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket options are not supported on Windows")
	}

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

func TestCreateListenersRollbackOnError(t *testing.T) {
	lc := new(net.ListenConfig)
	occupied, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = occupied.Close() })

	probe, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	freePort := probe.Addr().(*net.TCPAddr).Port
	require.NoError(t, probe.Close())

	freeAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort))
	listeners, err := tcplisten.CreateListeners([]string{freeAddr, occupied.Addr().String()})
	require.Error(t, err)
	require.Nil(t, listeners)

	// Rebinding the first port proves CreateListeners closed it on failure.
	rebound, err := lc.Listen(t.Context(), "tcp", freeAddr)
	require.NoError(t, err)
	require.NoError(t, rebound.Close())
}
