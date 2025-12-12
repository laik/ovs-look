// decoders.go provides value decoders for OVS flows.
package flow

import (
	"net"
	"strconv"
	"strings"
)

// DecodeDefault is the default decoder.
// It tries to convert into an integer value and, if it fails, returns the string.
func DecodeDefault(value string) interface{} {
	// Try parsing as integer (supports hex with 0x prefix)
	if i, err := strconv.ParseInt(value, 0, 64); err == nil {
		return i
	}
	return value
}

// DecodeFlag decodes a flag (returns true for existence).
func DecodeFlag(value string) (interface{}, error) {
	return true, nil
}

// DecodeInt decodes an integer value.
func DecodeInt(value string) (interface{}, error) {
	return strconv.ParseInt(value, 0, 64)
}

// DecodeTime decodes a time value (e.g., "1234.123s").
func DecodeTime(value string) (interface{}, error) {
	if value == "never" {
		return value, nil
	}
	value = strings.TrimSuffix(value, "s")
	return strconv.ParseFloat(value, 64)
}

// IntMask represents an integer value with a mask.
type IntMask struct {
	Value int64
	Mask  int64
	Size  int // Size in bits
}

// NewIntMask creates a new IntMask.
func NewIntMask(value, mask int64, size int) *IntMask {
	return &IntMask{
		Value: value,
		Mask:  mask,
		Size:  size,
	}
}

// MaxMask returns the maximum mask for the given size.
func (m *IntMask) MaxMask() int64 {
	return (1 << m.Size) - 1
}

// Fully returns true if fully masked.
func (m *IntMask) Fully() bool {
	return m.Mask == m.MaxMask()
}

// String returns the string representation.
func (m *IntMask) String() string {
	if m.Fully() {
		return strconv.FormatInt(m.Value, 10)
	}
	return strconv.FormatInt(m.Value, 16) + "/" + strconv.FormatInt(m.Mask, 16)
}

// DecodeIntMask decodes a value/mask pair for a specific bit size.
func DecodeIntMask(value string, size int) (*IntMask, error) {
	parts := strings.Split(value, "/")
	v, err := strconv.ParseInt(parts[0], 0, 64)
	if err != nil {
		return nil, err
	}

	mask := int64((1 << size) - 1) // Full mask
	if len(parts) > 1 {
		mask, err = strconv.ParseInt(parts[1], 0, 64)
		if err != nil {
			return nil, err
		}
	}

	return NewIntMask(v, mask, size), nil
}

// DecodeMask8 decodes an 8-bit mask.
func DecodeMask8(value string) (interface{}, error) {
	return DecodeIntMask(value, 8)
}

// DecodeMask16 decodes a 16-bit mask.
func DecodeMask16(value string) (interface{}, error) {
	return DecodeIntMask(value, 16)
}

// DecodeMask32 decodes a 32-bit mask.
func DecodeMask32(value string) (interface{}, error) {
	return DecodeIntMask(value, 32)
}

// DecodeMask64 decodes a 64-bit mask.
func DecodeMask64(value string) (interface{}, error) {
	return DecodeIntMask(value, 64)
}

// EthMask represents an Ethernet address with optional mask.
type EthMask struct {
	Addr net.HardwareAddr
	Mask net.HardwareAddr
}

// NewEthMask creates a new EthMask.
func NewEthMask(addr, mask net.HardwareAddr) *EthMask {
	return &EthMask{Addr: addr, Mask: mask}
}

// String returns the string representation.
func (e *EthMask) String() string {
	if e.Mask == nil {
		return e.Addr.String()
	}
	return e.Addr.String() + "/" + e.Mask.String()
}

// DecodeEthMask decodes an Ethernet address with optional mask.
func DecodeEthMask(value string) (interface{}, error) {
	parts := strings.Split(value, "/")
	addr, err := net.ParseMAC(parts[0])
	if err != nil {
		return nil, err
	}

	var mask net.HardwareAddr
	if len(parts) > 1 {
		mask, err = net.ParseMAC(parts[1])
		if err != nil {
			return nil, err
		}
	}

	return NewEthMask(addr, mask), nil
}

// IPMask represents an IP address with mask.
type IPMask struct {
	IP   net.IP
	Mask net.IPMask
	CIDR *net.IPNet
}

// NewIPMask creates a new IPMask.
func NewIPMask(ip net.IP, mask net.IPMask, cidr *net.IPNet) *IPMask {
	return &IPMask{IP: ip, Mask: mask, CIDR: cidr}
}

// String returns the string representation.
func (m *IPMask) String() string {
	if m.CIDR != nil {
		return m.CIDR.String()
	}
	if m.Mask != nil {
		return m.IP.String() + "/" + net.IP(m.Mask).String()
	}
	return m.IP.String()
}

// DecodeIPMask decodes an IP address with optional mask.
func DecodeIPMask(value string) (interface{}, error) {
	// Try parsing as CIDR first
	_, cidr, err := net.ParseCIDR(value)
	if err == nil {
		return NewIPMask(nil, nil, cidr), nil
	}

	// Try parsing as IP/mask
	parts := strings.Split(value, "/")
	ip := net.ParseIP(parts[0])
	if ip == nil {
		return nil, ErrParse
	}

	if len(parts) > 1 {
		mask := net.ParseIP(parts[1])
		if mask != nil {
			return NewIPMask(ip, net.IPMask(mask), nil), nil
		}
	}

	return NewIPMask(ip, nil, nil), nil
}

// DecodeIPv4Mask decodes an IPv4 address with optional mask.
func DecodeIPv4Mask(value string) (interface{}, error) {
	return DecodeIPMask(value)
}

// DecodeIPv6Mask decodes an IPv6 address with optional mask.
func DecodeIPv6Mask(value string) (interface{}, error) {
	return DecodeIPMask(value)
}

// TCPFlags represents TCP flags.
type TCPFlags struct {
	Value uint16
	Mask  uint16
}

// TCP flag constants.
const (
	TCPFlagFIN = 0x001
	TCPFlagSYN = 0x002
	TCPFlagRST = 0x004
	TCPFlagPSH = 0x008
	TCPFlagACK = 0x010
	TCPFlagURG = 0x020
	TCPFlagECE = 0x040
	TCPFlagCWR = 0x080
	TCPFlagNS  = 0x100
)

// TCP flag names.
var tcpFlagNames = map[string]uint16{
	"fin": TCPFlagFIN,
	"syn": TCPFlagSYN,
	"rst": TCPFlagRST,
	"psh": TCPFlagPSH,
	"ack": TCPFlagACK,
	"urg": TCPFlagURG,
	"ece": TCPFlagECE,
	"cwr": TCPFlagCWR,
	"ns":  TCPFlagNS,
}

// DecodeTCPFlags decodes TCP flags.
func DecodeTCPFlags(value string) (interface{}, error) {
	parts := strings.Split(value, "/")

	parseFlags := func(s string) (uint16, error) {
		// Try as hex number
		if strings.HasPrefix(s, "0x") {
			v, err := strconv.ParseUint(s[2:], 16, 16)
			if err != nil {
				return 0, err
			}
			return uint16(v), nil
		}

		// Try as flag names
		var flags uint16
		for _, name := range strings.Split(s, "+") {
			if f, ok := tcpFlagNames[strings.ToLower(name)]; ok {
				flags |= f
			}
		}
		return flags, nil
	}

	v, err := parseFlags(parts[0])
	if err != nil {
		return nil, err
	}

	mask := uint16(0x1ff) // All flags
	if len(parts) > 1 {
		mask, err = parseFlags(parts[1])
		if err != nil {
			return nil, err
		}
	}

	return &TCPFlags{Value: v, Mask: mask}, nil
}

// String returns a string representation of the TCP flags.
func (f *TCPFlags) String() string {
	var names []string
	for name, flag := range tcpFlagNames {
		if f.Value&flag != 0 {
			names = append(names, name)
		}
	}
	return strings.Join(names, "+")
}
