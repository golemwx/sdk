package messagetype

import (
	"testing"
	"time"

	"github.com/golemwx/sdk/topic"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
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

// TestQuoteMetadataRoundTrip 验证完整引用元数据复用 Message 字段后经 protobuf 编解码不丢字段
func TestQuoteMetadataRoundTrip(test *testing.T) {
	const maxID uint64 = ^uint64(0)
	createdAt := timestamppb.New(time.Unix(1700000000, 0))
	message := &Message{
		ID: maxID,
		Quote: &Message{
			ID:        maxID,
			Type:      &Type{Code: 49, Desc: "应用卡片", Topic: topic.MessageAppCard, Direction: DirectionMutual},
			Sender:    &contacttype.Contact{Username: "room@chatroom", Nickname: "张三"},
			Member:    &chatroomtype.Member{Chatroom: "room@chatroom", Username: "wxid_member", Nickname: "成员昵称", DisplayName: "群昵称"},
			Content:   "原消息内容",
			Raw:       "<msg>原消息</msg>",
			Timestamp: createdAt,
			Data:      &Message_Text{Text: &Text{Content: "原消息内容"}},
		},
	}

	data, err := proto.Marshal(message)
	if err != nil {
		test.Fatalf("编码引用消息失败：%v", err)
	}

	decoded := new(Message)
	if err := proto.Unmarshal(data, decoded); err != nil {
		test.Fatalf("解码引用消息失败：%v", err)
	}

	if !proto.Equal(message, decoded) {
		test.Fatalf("引用消息编解码不一致：收到 %v，期望 %v", decoded, message)
	}
	quote := decoded.GetQuote()
	if quote.GetID() != maxID || quote.GetType().GetCode() != 49 ||
		quote.GetSender().GetUsername() != "room@chatroom" || quote.GetSender().GetNickname() != "张三" ||
		quote.GetMember().GetUsername() != "wxid_member" || quote.GetContent() != "原消息内容" ||
		!quote.GetTimestamp().AsTime().Equal(createdAt.AsTime()) {
		test.Fatalf("引用元数据字段丢失：%v", quote)
	}
}
