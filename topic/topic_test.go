package topic

import "testing"

// TestMatch 验证根主题、分支主题与双冒号边界，避免误匹配相似名称
func TestMatch(test *testing.T) {
	cases := []struct {
		name         string // 用例名称
		subscription string // 订阅主题
		actual       string // 事件主题
		want         bool   // 是否覆盖
	}{
		{"相等", MessageText, MessageText, true},
		{"消息根主题", MessageAll, MessagePat, true},
		{"系统消息分支", MessageSystem, MessageRevoked, true},
		{"群成员分支", ChatroomMemberAll, ChatroomMemberJoined, true},
		{"文件分支", MessageFile, MessageFileAttach, true},
		{"相似业务名", ContactAll, "contact_extra::updated", false},
		{"相似子主题", MessageText, "message::text_extra", false},
		{"父主题不反向匹配", MessagePat, MessageSystem, false},
		{"不同模块", SystemAll, MessageSystem, false},
		{"无通配符语法", "message::*", MessageText, false},
		{"空订阅", "", MessageText, false},
		{"空事件", MessageAll, "", false},
		{"都为空", "", "", false},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			if actual := Match(item.subscription, item.actual); actual != item.want {
				test.Fatalf("Match(%q, %q) = %v，期望 %v", item.subscription, item.actual, actual, item.want)
			}
		})
	}
}
