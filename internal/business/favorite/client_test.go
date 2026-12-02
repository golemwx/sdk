package favorite

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	favoriteability "github.com/golemwx/sdk/business/favorite"
	favoriterpc "github.com/golemwx/sdk/internal/rpc/favorite"
	"github.com/golemwx/sdk/internal/transport"
	favoritetype "github.com/golemwx/sdk/types/favorite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// favoriteImplementation 记录 RPC 参数并返回公开收藏结果
type favoriteImplementation struct {
	calls    []string                // 收到的业务调用
	ids      []int32                 // 收到的收藏标识
	key      []byte                  // 收到的同步游标
	receiver string                  // 收到的分享接收者
	shareIDs []uint32                // 收到的分享收藏标识
	scene    uint32                  // 收到的分享场景
	cdnItems []*favoritetype.CDNItem // 收到的媒体检查项
	failure  error                   // 模拟收藏业务错误
}

// GetInfo 返回收藏空间信息
func (implementation *favoriteImplementation) GetInfo(ctx context.Context) (*favoritetype.Info, error) {
	implementation.calls = append(implementation.calls, "GetInfo")
	return &favoritetype.Info{UsedSize: 10, TotalSize: 20}, nil
}

// BatchGetItems 返回收藏内容
func (implementation *favoriteImplementation) BatchGetItems(ctx context.Context, ids []int32) (*favoritetype.BatchGetResult, error) {
	implementation.calls = append(implementation.calls, "BatchGetItems")
	implementation.ids = ids
	return &favoritetype.BatchGetResult{Items: []*favoritetype.Item{{ID: 3, Object: "content"}}}, implementation.failure
}

// BatchDelete 返回逐项删除结果
func (implementation *favoriteImplementation) BatchDelete(ctx context.Context, ids []int32) (*favoritetype.BatchDeleteResult, error) {
	implementation.calls = append(implementation.calls, "BatchDelete")
	implementation.ids = ids
	return &favoritetype.BatchDeleteResult{Results: []*favoritetype.DeleteEntry{{ID: 3, Code: 0}}}, implementation.failure
}

// Sync 返回当前页和下一页游标
func (implementation *favoriteImplementation) Sync(ctx context.Context, key []byte) (*favoritetype.SyncResult, error) {
	implementation.calls = append(implementation.calls, "Sync")
	implementation.key = key
	return &favoritetype.SyncResult{Items: []*favoritetype.SyncItem{{ID: 3, Type: 1}}, Key: []byte{2, 3}, HasMore: true}, nil
}

// Share 返回收藏分享链接
func (implementation *favoriteImplementation) Share(ctx context.Context, receiver string, ids []uint32, scene uint32) (*favoritetype.ShareResult, error) {
	implementation.calls = append(implementation.calls, "Share")
	implementation.receiver, implementation.shareIDs, implementation.scene = receiver, ids, scene
	return &favoritetype.ShareResult{Urls: []string{"https://example.test/share"}}, implementation.failure
}

// CheckCDN 返回媒体检查结果
func (implementation *favoriteImplementation) CheckCDN(ctx context.Context, items []*favoritetype.CDNItem) (*favoritetype.CheckCDNResult, error) {
	implementation.calls = append(implementation.calls, "CheckCDN")
	implementation.cdnItems = items
	return &favoritetype.CheckCDNResult{Entries: []*favoritetype.CDNEntry{{ID: "file", URL: "https://example.test/file"}}}, implementation.failure
}

// connectFavoriteService 建立经过真实编解码和错误拦截器的内存连接
func connectFavoriteService(test *testing.T, implementation favoriteability.Ability) (*Client, favoriterpc.ServiceClient) {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///favorite-test",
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
	return NewClient(connection), favoriterpc.NewServiceClient(connection)
}

// TestFavoriteServiceBoundary 验证收藏能力完整穿过 gRPC 编解码
func TestFavoriteServiceBoundary(test *testing.T) {
	implementation := &favoriteImplementation{}
	client, _ := connectFavoriteService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := client.GetInfo(ctx)
	if err != nil || info.GetUsedSize() != 10 || info.GetTotalSize() != 20 {
		test.Fatalf("收藏空间信息未传递：%v %v", info, err)
	}
	items, err := client.BatchGetItems(ctx, []int32{3})
	if err != nil || len(items.GetItems()) != 1 || items.GetItems()[0].GetObject() != "content" || !reflect.DeepEqual(implementation.ids, []int32{3}) {
		test.Fatalf("收藏内容或查询参数未传递：%v %v", items, err)
	}
	deleted, err := client.BatchDelete(ctx, []int32{3})
	if err != nil || len(deleted.GetResults()) != 1 || deleted.GetResults()[0].GetID() != 3 {
		test.Fatalf("逐项删除结果未传递：%v %v", deleted, err)
	}
	key := []byte{0, 1}
	syncResult, err := client.Sync(ctx, key)
	if err != nil || !reflect.DeepEqual(implementation.key, key) || !reflect.DeepEqual(syncResult.GetKey(), []byte{2, 3}) || !syncResult.GetHasMore() {
		test.Fatalf("收藏游标或分页状态未传递：%v %v", syncResult, err)
	}
	share, err := client.Share(ctx, "receiver", []uint32{3}, 2)
	if err != nil || len(share.GetUrls()) != 1 || share.GetUrls()[0] != "https://example.test/share" || implementation.receiver != "receiver" || implementation.scene != 2 {
		test.Fatalf("收藏分享数据未传递：%v %v", share, err)
	}
	cdnItems := []*favoritetype.CDNItem{{ID: "file", Head256MD5: "head", Size: 12, IsThumbnail: true}}
	cdnResult, err := client.CheckCDN(ctx, cdnItems)
	if err != nil || len(cdnResult.GetEntries()) != 1 || cdnResult.GetEntries()[0].GetURL() != "https://example.test/file" ||
		len(implementation.cdnItems) != 1 || implementation.cdnItems[0].GetID() != "file" ||
		implementation.cdnItems[0].GetHead256MD5() != "head" || implementation.cdnItems[0].GetSize() != 12 || !implementation.cdnItems[0].GetIsThumbnail() {
		test.Fatalf("收藏 CDN 数据未传递：%v %v", cdnResult, err)
	}
	if !reflect.DeepEqual(implementation.calls, []string{"GetInfo", "BatchGetItems", "BatchDelete", "Sync", "Share", "CheckCDN"}) {
		test.Fatalf("业务调用不完整：%v", implementation.calls)
	}
}

// TestFavoriteBusinessParameters 验证收藏业务参数和 Core 错误穿过 RPC
func TestFavoriteBusinessParameters(test *testing.T) {
	implementation := &favoriteImplementation{failure: status.Error(codes.InvalidArgument, "Core 收藏业务参数无效")}
	client, remote := connectFavoriteService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cases := []struct {
		name   string       // 收藏操作
		call   func() error // 调用公共客户端
		remote func() error // 直接调用 RPC 服务
		check  func() bool  // 确认下游参数未改写
	}{
		{name: "负收藏标识", call: func() error { _, err := client.BatchGetItems(ctx, []int32{-1, 0}); return err },
			remote: func() error {
				_, err := remote.BatchGetItems(ctx, &favoriterpc.BatchGetItemsRequest{Ids: []int32{-1, 0}})
				return err
			},
			check: func() bool { return reflect.DeepEqual(implementation.ids, []int32{-1, 0}) }},
		{name: "空收藏标识列表", call: func() error { _, err := client.BatchDelete(ctx, nil); return err },
			remote: func() error { _, err := remote.BatchDelete(ctx, &favoriterpc.BatchDeleteRequest{}); return err },
			check:  func() bool { return len(implementation.ids) == 0 }},
		{name: "空分享接收者及零标识", call: func() error { _, err := client.Share(ctx, " ", []uint32{0}, 0); return err },
			remote: func() error {
				_, err := remote.Share(ctx, &favoriterpc.ShareRequest{Receiver: " ", Ids: []uint32{0}})
				return err
			},
			check: func() bool {
				return implementation.receiver == " " && reflect.DeepEqual(implementation.shareIDs, []uint32{0})
			}},
		{name: "空 CDN 检查项", call: func() error { _, err := client.CheckCDN(ctx, nil); return err },
			remote: func() error { _, err := remote.CheckCDN(ctx, &favoriterpc.CheckCDNRequest{}); return err },
			check:  func() bool { return len(implementation.cdnItems) == 0 }},
		{name: "CDN 标识和摘要缺失", call: func() error {
			_, err := client.CheckCDN(ctx, []*favoritetype.CDNItem{{Size: 1}})
			return err
		}, remote: func() error {
			_, err := remote.CheckCDN(ctx, &favoriterpc.CheckCDNRequest{Items: []*favoritetype.CDNItem{{Size: 1}}})
			return err
		}, check: func() bool {
			return len(implementation.cdnItems) == 1 && implementation.cdnItems[0].GetID() == "" &&
				implementation.cdnItems[0].GetMd5() == "" && implementation.cdnItems[0].GetSize() == 1
		}},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			implementation.calls = nil
			implementation.failure = status.Error(codes.InvalidArgument, "Core 收藏业务参数无效")
			for _, call := range []func() error{item.call, item.remote} {
				if err := call(); status.Code(err) != codes.InvalidArgument ||
					status.Convert(err).Message() != "Core 收藏业务参数无效" {
					test.Fatalf("下游业务错误分类或说明未保留：%v", err)
				}
			}
			if !item.check() {
				test.Fatal("收藏业务参数被提前改写")
			}
			if len(implementation.calls) != 2 {
				test.Fatalf("无效业务参数未透传到实现：%v", implementation.calls)
			}
		})
	}
}

// TestFavoriteMissingCDNItem 验证空媒体项结构仍在客户端和服务端边界拒绝
func TestFavoriteMissingCDNItem(test *testing.T) {
	implementation := &favoriteImplementation{}
	client, _ := connectFavoriteService(test, implementation)
	items := []*favoritetype.CDNItem{nil}
	if _, err := client.CheckCDN(test.Context(), items); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("客户端应拒绝空媒体项结构：%v", err)
	}
	target := &server{implementation: implementation}
	if _, err := target.CheckCDN(test.Context(), &favoriterpc.CheckCDNRequest{Items: items}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("服务端应拒绝空媒体项结构：%v", err)
	}
	if len(implementation.calls) != 0 {
		test.Fatal("空媒体项结构不能进入下游实现")
	}
}
