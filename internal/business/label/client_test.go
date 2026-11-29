package label

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	labelability "github.com/golemwx/sdk/business/label"
	labelrpc "github.com/golemwx/sdk/internal/rpc/label"
	"github.com/golemwx/sdk/internal/transport"
	labeltype "github.com/golemwx/sdk/types/label"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// labelImplementation 记录 RPC 参数并返回公开标签数据
type labelImplementation struct {
	deletedIDs []uint32 // 收到的删除标签标识
	updatedID  uint32   // 收到的修改标签标识
	updated    string   // 收到的新标签名称
	usernames  []string // 收到的联系人用户名
	labelIDs   []uint32 // 收到的完整标签集合
}

// List 返回联系人标签列表
func (implementation *labelImplementation) List(ctx context.Context) ([]*labeltype.Label, error) {
	return []*labeltype.Label{{ID: 1, Name: "朋友"}}, nil
}

// Add 返回新建联系人标签
func (implementation *labelImplementation) Add(ctx context.Context, name string) (*labeltype.Label, error) {
	return &labeltype.Label{ID: 2, Name: name}, nil
}

// Delete 记录待删除的标签标识
func (implementation *labelImplementation) Delete(ctx context.Context, ids []uint32) error {
	implementation.deletedIDs = ids
	return nil
}

// Update 记录待修改的标签
func (implementation *labelImplementation) Update(ctx context.Context, id uint32, name string) error {
	implementation.updatedID, implementation.updated = id, name
	return nil
}

// ModifyContactLabels 记录联系人和完整标签集合
func (implementation *labelImplementation) ModifyContactLabels(ctx context.Context, usernames []string, ids []uint32) error {
	implementation.usernames, implementation.labelIDs = usernames, ids
	return nil
}

// connectLabelService 建立经过真实编解码和错误拦截器的内存连接
func connectLabelService(test *testing.T, implementation labelability.Ability) (*Client, labelrpc.ServiceClient) {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///label-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		server.Stop()
		_ = listener.Close()
		<-done
		test.Fatal(err)
	}
	test.Cleanup(func() {
		_ = connection.Close()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	return NewClient(connection), labelrpc.NewServiceClient(connection)
}

// TestLabelServiceBoundary 验证标签能力、完整替换和空集合清除穿过 gRPC 编解码
func TestLabelServiceBoundary(test *testing.T) {
	implementation := &labelImplementation{}
	client, _ := connectLabelService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	labels, err := client.List(ctx)
	if err != nil || len(labels) != 1 || labels[0].GetName() != "朋友" {
		test.Fatalf("标签列表未传递：%v %v", labels, err)
	}
	created, err := client.Add(ctx, "重要")
	if err != nil || created.GetID() != 2 || created.GetName() != "重要" {
		test.Fatalf("新建标签未传递：%v %v", created, err)
	}
	if err := client.Delete(ctx, []uint32{1, ^uint32(0)}); err != nil || !reflect.DeepEqual(implementation.deletedIDs, []uint32{1, ^uint32(0)}) {
		test.Fatalf("删除标签标识未传递：%v %v", implementation.deletedIDs, err)
	}
	if err := client.Update(ctx, 2, "常用"); err != nil || implementation.updatedID != 2 || implementation.updated != "常用" {
		test.Fatalf("标签修改未传递：%d %q %v", implementation.updatedID, implementation.updated, err)
	}
	if err := client.ModifyContactLabels(ctx, []string{"alice", "bob"}, []uint32{2}); err != nil || !reflect.DeepEqual(implementation.usernames, []string{"alice", "bob"}) || !reflect.DeepEqual(implementation.labelIDs, []uint32{2}) {
		test.Fatalf("联系人标签替换未传递：%v %v %v", implementation.usernames, implementation.labelIDs, err)
	}
	if err := client.ModifyContactLabels(ctx, []string{"alice"}, nil); err != nil || len(implementation.labelIDs) != 0 {
		test.Fatalf("空标签集合未作为清除操作传递：%v %v", implementation.labelIDs, err)
	}
}

// TestLabelValidation 验证客户端与服务端拒绝无效标签参数
func TestLabelValidation(test *testing.T) {
	client, remote := connectLabelService(test, &labelImplementation{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cases := []struct {
		name string
		call func() error
	}{
		{name: "空标签名称", call: func() error { _, err := client.Add(ctx, " "); return err }},
		{name: "空删除标识", call: func() error { return client.Delete(ctx, nil) }},
		{name: "零标签标识", call: func() error { return client.Update(ctx, 0, "名称") }},
		{name: "空联系人列表", call: func() error { return client.ModifyContactLabels(ctx, nil, []uint32{1}) }},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			if err := item.call(); status.Code(err) != codes.InvalidArgument {
				test.Fatalf("参数错误分类不正确：%v", err)
			}
		})
	}
	if _, err := remote.Add(ctx, &labelrpc.AddRequest{}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("服务端必须拒绝空标签名称：%v", err)
	}
}
