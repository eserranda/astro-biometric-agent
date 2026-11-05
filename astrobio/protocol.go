package astrobio

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"
)

// PrintHex mencetak isi slice byte ke terminal dalam format heksadesimal untuk kebutuhan debugging protokol.
func PrintHex(title string, buf []byte) {
	fmt.Printf("%s %q\n", title, hex.EncodeToString(buf))
}

func createCheckSum(buf []byte) uint16 {
	l := len(buf)
	checksum := 0
	idx := 0

	for l > 1 {
		c := int(binary.LittleEndian.Uint16(buf[idx : idx+2]))
		checksum += c
		idx += 2

		if checksum > USHRT_MAX {
			checksum -= USHRT_MAX
		}
		l -= 2
	}

	if l > 0 {
		checksum += int(buf[len(buf)-1])
	}

	for checksum > USHRT_MAX {
		checksum -= USHRT_MAX
	}

	checksum = ^checksum
	for checksum < 0 {
		checksum += USHRT_MAX
	}

	return uint16(checksum)
}

func createHeader(command int, commandString []byte, sessionID int, replyID int) ([]byte, error) {
	buf := make([]byte, 8+len(commandString))
	binary.LittleEndian.PutUint16(buf[0:2], uint16(command))
	binary.LittleEndian.PutUint16(buf[2:4], 0)
	binary.LittleEndian.PutUint16(buf[4:6], uint16(sessionID))
	binary.LittleEndian.PutUint16(buf[6:8], uint16(replyID))
	copy(buf[8:], commandString)

	checksum := createCheckSum(buf)

	replyID++
	if replyID >= USHRT_MAX {
		replyID -= USHRT_MAX
	}

	binary.LittleEndian.PutUint16(buf[2:4], checksum)
	binary.LittleEndian.PutUint16(buf[6:8], uint16(replyID))

	return buf, nil
}

func createTCPTop(packet []byte) ([]byte, error) {
	top := make([]byte, 8+len(packet))
	binary.LittleEndian.PutUint16(top[0:2], uint16(MACHINE_PREPARE_DATA_1))
	binary.LittleEndian.PutUint16(top[2:4], uint16(MACHINE_PREPARE_DATA_2))
	binary.LittleEndian.PutUint32(top[4:8], uint32(len(packet)))
	copy(top[8:], packet)
	return top, nil
}

func testTCPTop(packet []byte) int {
	if len(packet) <= 8 {
		return 0
	}

	h0 := int(binary.LittleEndian.Uint16(packet[0:2]))
	h1 := int(binary.LittleEndian.Uint16(packet[2:4]))
	length := int(binary.LittleEndian.Uint32(packet[4:8]))

	if h0 == MACHINE_PREPARE_DATA_1 || h1 == MACHINE_PREPARE_DATA_2 {
		return length
	}

	return 0
}

// makeCommKey mengacak PIN/password dan sessionID menjadi kunci otentikasi sesi ke mesin (CMD_AUTH).
func makeCommKey(key, sessionID int, ticks int) ([]byte, error) {
	k := 0
	for i := uint(0); i < 32; i++ {
		if (key & (1 << i)) > 0 {
			k = (k<<1 | 1)
		} else {
			k = k << 1
		}
	}
	k += sessionID

	pack := make([]byte, 4)
	binary.LittleEndian.PutUint32(pack, uint32(k))

	pack[0] ^= byte('Z')
	pack[1] ^= byte('K')
	pack[2] ^= byte('S')
	pack[3] ^= byte('O')

	h0 := binary.LittleEndian.Uint16(pack[0:2])
	h1 := binary.LittleEndian.Uint16(pack[2:4])
	binary.LittleEndian.PutUint16(pack[0:2], h1)
	binary.LittleEndian.PutUint16(pack[2:4], h0)

	b := byte(0xFF & ticks)
	pack[0] ^= b
	pack[1] ^= b
	pack[2] = b
	pack[3] ^= b

	return pack, nil
}

func getDataSize(rescode int, data []byte) (int, error) {
	if rescode == CMD_PREPARE_DATA {
		if len(data) < 4 {
			return 0, errors.New("insufficient data to read size")
		}
		return int(binary.LittleEndian.Uint32(data[:4])), nil
	}
	return 0, nil
}

func (d *Device) readSize() (int, error) {
	if _, err := d.sendCommand(CMD_GET_FREE_SIZES, nil, 1024); err != nil {
		return 0, err
	}

	if len(d.lastData) >= 80 {
		d.lastData = d.lastData[:80]
		// Indeks ke-8 dari 20 nilai int32 -> berada pada posisi byte 32..36
		recordCount := int(int32(binary.LittleEndian.Uint32(d.lastData[32:36])))
		return recordCount, nil
	}

	return 0, nil
}

func (d *Device) readWithBuffer(command, fct, ext int) ([]byte, int, error) {
	// Format paket {"b", "h", "i", "i"} -> 1 + 2 + 4 + 4 = 11 byte
	commandString := make([]byte, 11)
	commandString[0] = 1
	binary.LittleEndian.PutUint16(commandString[1:3], uint16(int16(command)))
	binary.LittleEndian.PutUint32(commandString[3:7], uint32(int32(fct)))
	binary.LittleEndian.PutUint32(commandString[7:11], uint32(int32(ext)))

	res, err := d.sendCommand(CMD_PREPARE_BUFFER, commandString, 1024)
	if err != nil {
		return nil, 0, err
	}

	if !res.Status {
		return nil, 0, errors.New("RWB not supported by device")
	}

	if res.Code == CMD_DATA {
		if need := res.TCPLength - 8 - len(d.lastData); need > 0 {
			moreData, err := d.receiveRawData(need)
			if err != nil {
				return nil, 0, err
			}
			data := append(d.lastData, moreData...)
			return data, len(data), nil
		}
		return d.lastData, len(d.lastData), nil
	}

	if len(d.lastData) < 5 {
		return nil, 0, errors.New("buffer response too short to read size")
	}

	size := int(binary.LittleEndian.Uint32(d.lastData[1:5]))
	remain := size % MAX_CHUNK
	packets := (size - remain) / MAX_CHUNK

	data := make([]byte, 0, size)
	start := 0

	for i := 0; i < packets; i++ {
		chunk, err := d.readChunk(start, MAX_CHUNK)
		if err != nil {
			return nil, 0, err
		}
		data = append(data, chunk...)
		start += MAX_CHUNK
	}

	if remain > 0 {
		chunk, err := d.readChunk(start, remain)
		if err != nil {
			return nil, 0, err
		}
		data = append(data, chunk...)
		start += remain
	}

	if err := d.freeData(); err != nil {
		return nil, 0, err
	}

	return data, start, nil
}

func (d *Device) freeData() error {
	_, err := d.sendCommand(CMD_FREE_DATA, nil, 8)
	return err
}

func (d *Device) readChunk(start, size int) ([]byte, error) {
	var lastErr error

	commandString := make([]byte, 8)
	binary.LittleEndian.PutUint32(commandString[0:4], uint32(int32(start)))
	binary.LittleEndian.PutUint32(commandString[4:8], uint32(int32(size)))

	for i := 0; i < 3; i++ {
		res, err := d.sendCommand(CMD_READ_BUFFER, commandString, size+32)
		if err != nil {
			lastErr = err
			continue
		}

		data, err := d.receiveChunk(res.Code, res.TCPLength)
		if err != nil {
			lastErr = err
			continue
		}

		return data, nil
	}

	if lastErr != nil {
		return nil, lastErr
	}

	return nil, errors.New("failed to read chunk after retries")
}

func (d *Device) receiveChunk(responseCode int, tcpLength int) ([]byte, error) {
	switch responseCode {
	case CMD_DATA:
		if need := tcpLength - 8 - len(d.lastData); need > 0 {
			moreData, err := d.receiveRawData(need)
			if err != nil {
				return nil, err
			}
			return append(d.lastData, moreData...), nil
		}
		return d.lastData, nil

	case CMD_PREPARE_DATA:
		data := []byte{}
		size, err := getDataSize(responseCode, d.lastData)
		if err != nil {
			return nil, err
		}

		var dataReceived []byte
		if len(d.lastData) >= 8+size {
			dataReceived = d.lastData[8:]
		} else {
			extra, err := d.receiveData(size + 32)
			if err != nil {
				return nil, err
			}
			dataReceived = append(d.lastData[8:], extra...)
		}

		chunkBytes, brokenHeader, err := d.receiveTCPData(dataReceived, size)
		if err != nil {
			return nil, err
		}

		data = append(data, chunkBytes...)

		if len(brokenHeader) < 16 {
			extra, err := d.receiveData(16)
			if err != nil {
				return nil, err
			}
			dataReceived = append(brokenHeader, extra...)
		} else {
			dataReceived = brokenHeader
		}

		if n := 16 - len(dataReceived); n > 0 {
			extra, err := d.receiveData(n)
			if err != nil {
				return nil, err
			}
			dataReceived = append(dataReceived, extra...)
		}

		if len(dataReceived) < 16 {
			return nil, errors.New("incomplete trailing ACK packet")
		}

		resCode := int(binary.LittleEndian.Uint16(dataReceived[8:10]))
		if resCode == CMD_ACK_OK {
			return data, nil
		}

		return []byte{}, nil

	default:
		return nil, fmt.Errorf("invalid chunk response code: %d", responseCode)
	}
}

func (d *Device) receiveTCPData(packet []byte, size int) ([]byte, []byte, error) {
	tcplength := testTCPTop(packet)
	data := []byte{}

	if tcplength <= 0 {
		return nil, data, errors.New("incorrect TCP packet header")
	}

	if n := (tcplength - 8); n < size {
		receivedData, brokenHeader, err := d.receiveTCPData(packet, n)
		if err != nil {
			return nil, nil, err
		}

		data = append(data, receivedData...)
		size -= len(receivedData)

		packet = append(packet, brokenHeader...)
		extra, err := d.receiveData(size + 16)
		if err != nil {
			return nil, nil, err
		}
		packet = append(packet, extra...)

		receivedData, brokenHeader, err = d.receiveTCPData(packet, size)
		if err != nil {
			return nil, nil, err
		}
		data = append(data, receivedData...)
		return data, brokenHeader, nil
	}

	packetSize := len(packet)
	if packetSize < 16 {
		return nil, nil, errors.New("packet too short for header")
	}

	responseCode := int(binary.LittleEndian.Uint16(packet[8:10]))

	if packetSize >= size+32 {
		if responseCode == CMD_DATA {
			return packet[16 : size+16], packet[size+16:], nil
		}
		return nil, nil, errors.New("incorrect response code in TCP data")
	}

	if packetSize > size+16 {
		data = append(data, packet[16:size+16]...)
	} else {
		data = append(data, packet[16:packetSize]...)
	}

	size -= (packetSize - 16)
	brokenHeader := []byte{}

	if size < 0 {
		brokenHeader = packet[len(packet)+size:]
	} else if size > 0 {
		rawData, err := d.receiveRawData(size)
		if err != nil {
			return nil, nil, err
		}
		data = append(data, rawData...)
	}

	return data, brokenHeader, nil
}

// receiveData menggantikan fungsi mustReceiveData lama yang menggunakan panic dengan penanganan error yang aman.
func (d *Device) receiveData(size int) ([]byte, error) {
	if d.conn == nil {
		return nil, errors.New("connection is closed")
	}
	_ = d.conn.SetReadDeadline(time.Now().Add(d.readTimeout))
	data := make([]byte, size)
	n, err := d.conn.Read(data)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errors.New("received 0 bytes from device")
	}
	return data[:n], nil
}

func (d *Device) receiveRawData(size int) ([]byte, error) {
	if d.conn == nil {
		return nil, errors.New("connection is closed")
	}
	data := make([]byte, 0, size)

	for size > 0 {
		_ = d.conn.SetReadDeadline(time.Now().Add(d.readTimeout))
		chunkData := make([]byte, size)
		n, err := d.conn.Read(chunkData)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if n == 0 {
			break
		}

		data = append(data, chunkData[:n]...)
		size -= n
	}

	return data, nil
}

func (d *Device) decodeTime(packet []byte) (time.Time, error) {
	if len(packet) < 4 {
		return time.Time{}, errors.New("invalid time packet length")
	}

	t := int(binary.LittleEndian.Uint32(packet[:4]))

	second := t % 60
	t /= 60

	minute := t % 60
	t /= 60

	hour := t % 24
	t /= 24

	day := t%31 + 1
	t /= 31

	month := t%12 + 1
	t /= 12

	year := t + 2000
	return time.Date(year, time.Month(month), day, hour, minute, second, 0, d.loc), nil
}

func (d *Device) encodeTime(t time.Time) []byte {
	t = t.In(d.loc)
	val := (((t.Year()%100)*12*31+((int(t.Month())-1)*31)+t.Day()-1)*(24*60*60) +
		(t.Hour()*60+t.Minute())*60 + t.Second())

	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, uint32(val))
	return buf
}
