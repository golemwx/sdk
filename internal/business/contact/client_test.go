package contact

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

// TestClientContext 验证所有联系人入口拒绝空上下文且保留取消语义
func TestClientContext(test *testing.T) {
	client := &Client{}
	operations := []struct {
		name string       // 联系人操作名称
		call func() error // 使用空上下文发起的调用
	}{
		{name: "get", call: func() error { _, err := client.Get(nil, "key"); return err }},
		{name: "list", call: func() error { _, err := client.List(nil); return err }},
		{name: "set_remark", call: func() error { return client.SetRemark(nil, "key", "remark") }},
		{name: "search", call: func() error { _, err := client.Search(nil, "key"); return err }},
		{name: "blacklist_add", call: func() error { return client.BlacklistAdd(nil, "key") }},
		{name: "blacklist_remove", call: func() error { return client.BlacklistRemove(nil, "key") }},
		{name: "delete", call: func() error { return client.Delete(nil, "key") }},
		{name: "get_owner", call: func() error { _, err := client.GetOwner(nil); return err }},
	}
	for _, operation := range operations {
		if err := operation.call(); err == nil {
			test.Errorf("%s 必须拒绝空上下文", operation.name)
		}
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := func() error { _, err := client.Get(canceled, "key"); return err }(); status.Code(err) != codes.Canceled {
		test.Fatalf("取消语义丢失：%v", err)
	}
}
