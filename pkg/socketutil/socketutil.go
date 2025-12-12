// Package socketutil provides socket utility functions for OVS operations.
package socketutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("socket_util")

// Common errors.
var (
	ErrInvalidAddress  = errors.New("invalid address format")
	ErrUnsupportedType = errors.New("unsupported connection type")
	ErrConnecting      = errors.New("connection in progress")
)

// ParseTarget parses a connection target string in the form "TYPE:ARGS".
// Supported types: unix, tcp, tcp6, ssl.
func ParseTarget(target string) (network, address string, err error) {
	parts := strings.SplitN(target, ":", 2)
	if len(parts) < 2 {
		return "", "", ErrInvalidAddress
	}

	connType := strings.ToLower(parts[0])
	address = parts[1]

	switch connType {
	case "unix":
		return "unix", address, nil
	case "tcp":
		return "tcp", address, nil
	case "tcp6":
		return "tcp6", address, nil
	case "ssl":
		return "ssl", address, nil
	case "punix":
		return "punix", address, nil
	case "ptcp":
		return "ptcp", address, nil
	case "pssl":
		return "pssl", address, nil
	default:
		return "", "", fmt.Errorf("unsupported connection type: %s", connType)
	}
}

// ParseAddress parses an address string of the form "host:port" or just "port".
func ParseAddress(address string, defaultPort int) (host string, port int, err error) {
	if strings.Contains(address, ":") {
		host, portStr, err := net.SplitHostPort(address)
		if err != nil {
			return "", 0, err
		}
		port, err = strconv.Atoi(portStr)
		if err != nil {
			return "", 0, err
		}
		return host, port, nil
	}

	// Just a port number
	port, err = strconv.Atoi(address)
	if err != nil {
		// Just a hostname, use default port
		return address, defaultPort, nil
	}
	return "", port, nil
}

// MakeUnixSocket creates a Unix domain socket.
func MakeUnixSocket(connectPath string) (net.Conn, error) {
	return net.Dial("unix", connectPath)
}

// MakeUnixSocketNonBlocking creates a non-blocking Unix domain socket.
func MakeUnixSocketNonBlocking(connectPath string) (net.Conn, error) {
	d := net.Dialer{
		Timeout: 0,
	}
	return d.Dial("unix", connectPath)
}

// MakeTCPSocket creates a TCP socket connection.
func MakeTCPSocket(address string) (net.Conn, error) {
	return net.Dial("tcp", address)
}

// MakeTCPSocketNonBlocking creates a non-blocking TCP socket connection.
func MakeTCPSocketNonBlocking(address string) (net.Conn, error) {
	d := net.Dialer{
		Timeout: 0,
	}
	return d.Dial("tcp", address)
}

// DialContext dials using the given context.
func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{}
	return d.DialContext(ctx, network, address)
}

// DialWithTimeout dials with a timeout.
func DialWithTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout(network, address, timeout)
}

// ListenUnix creates a Unix domain socket listener.
func ListenUnix(path string) (net.Listener, error) {
	// Remove existing socket file if it exists
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return net.Listen("unix", path)
}

// ListenTCP creates a TCP listener.
func ListenTCP(address string) (net.Listener, error) {
	return net.Listen("tcp", address)
}

// SetNonBlocking sets a file descriptor to non-blocking mode.
func SetNonBlocking(fd int) error {
	return syscall.SetNonblock(fd, true)
}

// SetDSCP sets the DSCP value on a connection.
func SetDSCP(conn net.Conn, dscp int) error {
	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		return nil // Not a TCP connection, skip
	}

	rawConn, err := tcpConn.SyscallConn()
	if err != nil {
		return err
	}

	var sysErr error
	err = rawConn.Control(func(fd uintptr) {
		// Set IP_TOS for IPv4 or IPV6_TCLASS for IPv6
		sysErr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_TOS, dscp<<2)
	})

	if err != nil {
		return err
	}
	return sysErr
}

// CheckConnectionCompletion checks if a non-blocking connect has completed.
func CheckConnectionCompletion(conn net.Conn) error {
	// In Go, dial blocks until connection is complete or fails,
	// so this is mainly for compatibility
	if conn == nil {
		return errors.New("connection is nil")
	}
	return nil
}

// IsTemporaryError returns true if the error is temporary and the operation should be retried.
func IsTemporaryError(err error) bool {
	if err == nil {
		return false
	}

	// Check for specific error types
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Temporary() || netErr.Timeout()
	}

	// Check for syscall errors
	var sysErr syscall.Errno
	if errors.As(err, &sysErr) {
		return sysErr == syscall.EAGAIN || sysErr == syscall.EWOULDBLOCK || sysErr == syscall.EINTR
	}

	return false
}

// IsConnRefused returns true if the error indicates a connection was refused.
func IsConnRefused(err error) bool {
	if err == nil {
		return false
	}

	var sysErr syscall.Errno
	if errors.As(err, &sysErr) {
		return sysErr == syscall.ECONNREFUSED
	}

	return strings.Contains(err.Error(), "connection refused")
}

// GetLocalAddr returns the local address of a connection.
func GetLocalAddr(conn net.Conn) string {
	if conn == nil {
		return ""
	}
	addr := conn.LocalAddr()
	if addr == nil {
		return ""
	}
	return addr.String()
}

// GetRemoteAddr returns the remote address of a connection.
func GetRemoteAddr(conn net.Conn) string {
	if conn == nil {
		return ""
	}
	addr := conn.RemoteAddr()
	if addr == nil {
		return ""
	}
	return addr.String()
}
