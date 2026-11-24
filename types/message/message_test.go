package messagetype

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestMessagePayloadRoundTrip 验证独立消息载荷、时间戳和聊天记录嵌套消息的编解码
func TestMessagePayloadRoundTrip(t *testing.T) {
	createdAt := timestamppb.New(time.Date(2026, time.November, 17, 7, 30, 0, 0, time.UTC))

	tests := []struct {
		name    string   // 业务场景
		message *Message // 待编解码的消息
	}{
		{
			name: "红包",
			message: &Message{
				Data: &Message_RedPacket{
					RedPacket: &RedPacket{
						Card:         &PaymentCard{InvalidTime: createdAt},
						PayMessageID: "pay-message-id",
					},
				},
			},
		},
		{
			name: "聊天记录复用文本消息",
			message: &Message{
				Data: &Message_Record{
					Record: &Record{
						Items: []*RecordItem{
							{
								NewMsgID:   18446744073709551615,
								CreateTime: createdAt,
								Message: &Message{
									ID: 18446744073709551615,
									Quote: &Message{ID: 18446744073709551614,
										Data: &Message_Image{Image: &Image{Media: &Media{FileID: "quoted-image"}}}},
									Data: &Message_Text{Text: &Text{Content: "记录文本"}},
								},
							},
						},
					},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data, err := proto.Marshal(test.message)
			if err != nil {
				t.Fatalf("编码消息失败: %v", err)
			}

			decoded := new(Message)
			if err := proto.Unmarshal(data, decoded); err != nil {
				t.Fatalf("解码消息失败: %v", err)
			}

			if !proto.Equal(test.message, decoded) {
				t.Fatalf("编解码后的消息不一致: got %v, want %v", decoded, test.message)
			}
		})
	}
}
