package texts

import (
	"encoding/hex"
	"encoding/json"

	"github.com/ellanetworks/smsc/smpp"
)

type Address struct {
	TON  int    `json:"ton"`
	NPI  int    `json:"npi"`
	Addr string `json:"addr"`
}

type PDU struct {
	Command              string  `json:"command"`
	Source               Address `json:"source"`
	Destination          Address `json:"destination"`
	ESMClass             int     `json:"esm_class"`
	ProtocolID           int     `json:"protocol_id"`
	PriorityFlag         int     `json:"priority_flag"`
	RegisteredDelivery   int     `json:"registered_delivery"`
	DataCoding           int     `json:"data_coding"`
	UserData             string  `json:"user_data"`
	UserMessageReference *int    `json:"user_message_reference"`
	SarMsgRefNum         *int    `json:"sar_msg_ref_num"`
	SarTotalSegments     *int    `json:"sar_total_segments"`
	SarSegmentSeqnum     *int    `json:"sar_segment_seqnum"`
	SourcePort           *int    `json:"source_port"`
	DestinationPort      *int    `json:"destination_port"`
	Peer                 string  `json:"peer"`
	MessageID            string  `json:"message_id"`
}

func pduOf(command string, m smpp.Message, peer string) PDU {
	data := m.ShortMessage
	if len(data) == 0 {
		data = m.Options.MessagePayload
	}

	return PDU{
		Command: command,
		Source:  Address{TON: int(m.Source.TON), NPI: int(m.Source.NPI), Addr: m.Source.Addr},
		Destination: Address{
			TON: int(m.Destination.TON), NPI: int(m.Destination.NPI), Addr: m.Destination.Addr,
		},
		ESMClass: int(m.ESMClass), ProtocolID: int(m.ProtocolID), PriorityFlag: int(m.PriorityFlag),
		RegisteredDelivery: int(m.RegisteredDelivery), DataCoding: int(m.DataCoding), UserData: hex.EncodeToString(data),
		UserMessageReference: optional16(m.Options.UserMessageReference), SarMsgRefNum: optional16(m.Options.SarMsgRefNum),
		SarTotalSegments: optional8(m.Options.SarTotalSegments), SarSegmentSeqnum: optional8(m.Options.SarSegmentSeqnum),
		SourcePort: optional16(m.Options.SourcePort), DestinationPort: optional16(m.Options.DestinationPort), Peer: peer,
	}
}

func optional16(v *uint16) *int {
	if v == nil {
		return nil
	}

	return new(int(*v))
}

func optional8(v *byte) *int {
	if v == nil {
		return nil
	}

	return new(int(*v))
}

func encodePDUs(pdus []PDU) string {
	b, err := json.Marshal(pdus)
	if err != nil {
		return "[]"
	}

	return string(b)
}

func DecodePDUs(s string) []PDU {
	var out []PDU
	if err := json.Unmarshal([]byte(s), &out); err != nil || out == nil {
		return []PDU{}
	}

	return out
}
