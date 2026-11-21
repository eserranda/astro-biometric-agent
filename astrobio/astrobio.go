package astrobio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Device merepresentasikan koneksi klien TCP ke mesin terminal biometrik (Sidik Jari / Wajah / Kartu RFID).
type Device struct {
	mu              sync.Mutex
	conn            *net.TCPConn
	sessionID       int
	replyID         int
	host            string
	port            int
	pin             int
	loc             *time.Location
	dialTimeout     time.Duration
	readTimeout     time.Duration
	keepAlivePeriod time.Duration
	lastData        []byte
	disabled        bool
}

// NewDevice membuat instance klien Device biometrik baru menggunakan opsi fungsional (Functional Options).
func NewDevice(host string, port int, opts ...Option) *Device {
	if port <= 0 {
		port = DefaultPort
	}

	d := &Device{
		host:            host,
		port:            port,
		pin:             0,
		loc:             time.Local,
		sessionID:       0,
		replyID:         USHRT_MAX - 1,
		dialTimeout:     DefaultDialTimeout,
		readTimeout:     DefaultReadSocketTimeout,
		keepAlivePeriod: DefaultKeepAlivePeriod,
	}

	for _, opt := range opts {
		opt(d)
	}

	return d
}

// New membuat instance klien Device biometrik baru dengan parameter eksplisit.
func New(host string, port int, pin int, timezone string) *Device {
	return NewDevice(
		host,
		port,
		WithPin(pin),
		WithTimezone(timezone),
	)
}

// Connect membuka sesi koneksi TCP dan melakukan jabat tangan (handshake) serta otentikasi dengan mesin biometrik.
func (d *Device) Connect() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conn != nil {
		return errors.New("already connected")
	}

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", d.host, d.port), d.dialTimeout)
	if err != nil {
		return err
	}

	tcpConnection, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		return errors.New("failed to cast net.Conn to *net.TCPConn")
	}

	if err := tcpConnection.SetKeepAlive(true); err != nil {
		_ = tcpConnection.Close()
		return err
	}

	if err := tcpConnection.SetKeepAlivePeriod(d.keepAlivePeriod); err != nil {
		_ = tcpConnection.Close()
		return err
	}

	d.conn = tcpConnection
	d.sessionID = 0
	d.replyID = 0

	res, err := d.sendCommand(CMD_CONNECT, nil, 8)
	if err != nil {
		_ = d.conn.Close()
		d.conn = nil
		return err
	}

	d.sessionID = res.CommandID

	// Jika mesin meminta otentikasi PIN / CommKey (CMD_ACK_UNAUTH)
	if res.Code == CMD_ACK_UNAUTH {
		commandString, err := makeCommKey(d.pin, d.sessionID, 50)
		if err != nil {
			_ = d.conn.Close()
			d.conn = nil
			return err
		}

		authRes, err := d.sendCommand(CMD_AUTH, commandString, 8)
		if err != nil {
			_ = d.conn.Close()
			d.conn = nil
			return err
		}

		if !authRes.Status {
			_ = d.conn.Close()
			d.conn = nil
			return errors.New("unauthorized connection: invalid device PIN")
		}
		return nil
	}

	if res.Code == CMD_ACK_OK {
		return nil
	}

	_ = d.conn.Close()
	d.conn = nil
	return fmt.Errorf("connect failed, response code: %d", res.Code)
}

// Disconnect mengakhiri sesi dengan mesin secara bersih dan menutup koneksi socket TCP.
func (d *Device) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conn == nil {
		return errors.New("already disconnected")
	}

	_, exitErr := d.sendCommand(CMD_EXIT, nil, 8)
	closeErr := d.conn.Close()
	d.conn = nil

	if exitErr != nil {
		return exitErr
	}
	return closeErr
}

// IsConnected mengembalikan nilai true apabila koneksi TCP ke mesin saat ini sedang aktif.
func (d *Device) IsConnected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conn != nil
}

// Clone menyalin konfigurasi Device ke instance baru dalam kondisi belum terkoneksi.
func (d *Device) Clone() *Device {
	return &Device{
		host:            d.host,
		port:            d.port,
		pin:             d.pin,
		loc:             d.loc,
		sessionID:       0,
		replyID:         USHRT_MAX - 1,
		dialTimeout:     d.dialTimeout,
		readTimeout:     d.readTimeout,
		keepAlivePeriod: d.keepAlivePeriod,
	}
}

func (d *Device) sendCommand(command int, commandString []byte, responseSize int) (*Response, error) {
	if d.conn == nil {
		return nil, errors.New("device not connected")
	}

	if commandString == nil {
		commandString = make([]byte, 0)
	}

	header, err := createHeader(command, commandString, d.sessionID, d.replyID)
	if err != nil {
		return nil, err
	}

	top, err := createTCPTop(header)
	if err != nil && err != io.EOF {
		return nil, err
	}

	if n, err := d.conn.Write(top); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, errors.New("failed to write command to socket")
	}

	_ = d.conn.SetReadDeadline(time.Now().Add(d.readTimeout))
	tcpDataReceived := make([]byte, responseSize+8)
	bytesReceived := 0
	for bytesReceived < 16 {
		n, err := d.conn.Read(tcpDataReceived[bytesReceived:])
		bytesReceived += n
		if err != nil {
			if err == io.EOF && bytesReceived >= 16 {
				break
			}
			return nil, fmt.Errorf("socket read error on command %d: %w", command, err)
		}
		if n == 0 {
			break
		}
	}

	tcpLength := testTCPTop(tcpDataReceived[:bytesReceived])
	if bytesReceived < 16 || tcpLength == 0 {
		return nil, errors.New("TCP packet invalid or incomplete")
	}

	resCode := int(binary.LittleEndian.Uint16(tcpDataReceived[8:10]))
	commandID := int(binary.LittleEndian.Uint16(tcpDataReceived[12:14]))
	d.replyID = int(binary.LittleEndian.Uint16(tcpDataReceived[14:16]))
	d.lastData = tcpDataReceived[16:bytesReceived]

	switch resCode {
	case CMD_ACK_OK, CMD_PREPARE_DATA, CMD_DATA:
		return &Response{
			Status:    true,
			Code:      resCode,
			TCPLength: tcpLength,
			CommandID: commandID,
			Data:      d.lastData,
			ReplyID:   d.replyID,
		}, nil
	default:
		return &Response{
			Status:    false,
			Code:      resCode,
			TCPLength: tcpLength,
			CommandID: commandID,
			Data:      d.lastData,
			ReplyID:   d.replyID,
		}, nil
	}
}
