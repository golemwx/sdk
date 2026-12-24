package moments

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	momentsability "github.com/golemwx/sdk/business/moments"
	"github.com/golemwx/sdk/internal/transport"
	momentstype "github.com/golemwx/sdk/types/moments"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// momentsImplementation 记录朋友圈 RPC 参数并返回公开结果
type momentsImplementation struct {
	calls            []string // 收到的业务调用
	id               uint64   // 收到的朋友圈标识
	key              []byte   // 收到的同步游标
	public           bool     // 收到的公开状态
	objectCreateTime int64    // 收到的朋友圈创建时间
	operation        *momentstype.Operation
	missing          bool // 返回空结果
}

// Timeline 返回时间线
func (implementation *momentsImplementation) Timeline(ctx context.Context, params *momentstype.TimelineParams) (*momentstype.TimelineResult, error) {
	implementation.calls = append(implementation.calls, "Timeline")
	if implementation.missing {
		return nil, nil
	}
	return &momentstype.TimelineResult{FirstPageMD5: params.GetFirstPageMD5()}, nil
}

// UserPage 返回用户页
func (implementation *momentsImplementation) UserPage(ctx context.Context, params *momentstype.UserPageParams) (*momentstype.UserPageResult, error) {
	implementation.calls = append(implementation.calls, "UserPage")
	return &momentstype.UserPageResult{FirstPageMD5: params.GetFirstPageMD5()}, nil
}

// Detail 返回朋友圈详情
func (implementation *momentsImplementation) Detail(ctx context.Context, id uint64) (*momentstype.DetailResult, error) {
	implementation.calls = append(implementation.calls, "Detail")
	implementation.id = id
	return &momentstype.DetailResult{Object: &momentstype.Object{ID: id}}, nil
}

// Post 返回发布结果
func (implementation *momentsImplementation) Post(ctx context.Context, params *momentstype.PostParams) (*momentstype.PostResult, error) {
	implementation.calls = append(implementation.calls, "Post")
	return &momentstype.PostResult{Object: &momentstype.Object{DescriptionXML: params.GetContent()}}, nil
}

// Comment 返回评论结果
func (implementation *momentsImplementation) Comment(ctx context.Context, params *momentstype.CommentParams) (*momentstype.CommentResult, error) {
	implementation.calls = append(implementation.calls, "Comment")
	implementation.objectCreateTime = params.GetObjectCreateTime()
	return &momentstype.CommentResult{Object: &momentstype.Object{
		ID:         params.GetID(),
		CreateTime: params.GetObjectCreateTime(),
		Comments:   []*momentstype.CommentInfo{{CreateTime: params.GetObjectCreateTime()}},
	}}, nil
}

// Operate 返回操作结果
func (implementation *momentsImplementation) Operate(ctx context.Context, operations []*momentstype.Operation) (*momentstype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "Operate")
	if len(operations) > 0 {
		implementation.operation = operations[0]
	}
	return &momentstype.OperateResult{Count: uint32(len(operations))}, nil
}

// Sync 返回一页同步结果
func (implementation *momentsImplementation) Sync(ctx context.Context, key []byte) (*momentstype.SyncResult, error) {
	implementation.calls = append(implementation.calls, "Sync")
	implementation.key = key
	return &momentstype.SyncResult{Key: []byte{2}, HasMore: true}, nil
}

// Delete 返回删除结果
func (implementation *momentsImplementation) Delete(ctx context.Context, id uint64) (*momentstype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "Delete")
	implementation.id = id
	return &momentstype.OperateResult{Count: 1}, nil
}

// SetPrivacy 返回隐私设置结果
func (implementation *momentsImplementation) SetPrivacy(ctx context.Context, id uint64, public bool) (*momentstype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "SetPrivacy")
	implementation.id, implementation.public = id, public
	return &momentstype.OperateResult{Count: 1}, nil
}

// connectMomentsService 建立经过真实编解码和错误拦截器的内存连接
func connectMomentsService(test *testing.T, implementation momentsability.Ability) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///moments-test",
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
	return NewClient(connection)
}

// TestMomentsServiceBoundary 验证朋友圈能力完整穿过 gRPC 编解码
func TestMomentsServiceBoundary(test *testing.T) {
	implementation := &momentsImplementation{}
	client := connectMomentsService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	timeline, err := client.Timeline(ctx, &momentstype.TimelineParams{FirstPageMD5: "timeline"})
	if err != nil || timeline.GetFirstPageMD5() != "timeline" {
		test.Fatalf("时间线结果未传递：%v %v", timeline, err)
	}
	page, err := client.UserPage(ctx, &momentstype.UserPageParams{FirstPageMD5: "page"})
	if err != nil || page.GetFirstPageMD5() != "page" {
		test.Fatalf("用户页结果未传递：%v %v", page, err)
	}
	detail, err := client.Detail(ctx, 9)
	if err != nil || detail.GetObject().GetID() != 9 || implementation.id != 9 {
		test.Fatalf("朋友圈详情未传递：%v %v", detail, err)
	}
	posted, err := client.Post(ctx, &momentstype.PostParams{Content: "content", ImagesURL: "https://example.test/i"})
	if err != nil || posted.GetObject().GetDescriptionXML() != "content" {
		test.Fatalf("朋友圈发布未传递：%v %v", posted, err)
	}
	commentCreateTime := int64(1)<<40 + 12345
	commented, err := client.Comment(ctx, &momentstype.CommentParams{
		ID:               7,
		Content:          "comment",
		ObjectCreateTime: commentCreateTime,
	})
	if err != nil || commented.GetObject().GetID() != 7 ||
		implementation.objectCreateTime != commentCreateTime ||
		commented.GetObject().GetCreateTime() != commentCreateTime ||
		commented.GetObject().GetComments()[0].GetCreateTime() != commentCreateTime {
		test.Fatalf("朋友圈评论未传递：%v %v", commented, err)
	}
	operation := &momentstype.Operation{ID: 8, Type: 2, Extend: []byte{1}}
	operated, err := client.Operate(ctx, []*momentstype.Operation{operation})
	if err != nil || operated.GetCount() != 1 || !reflect.DeepEqual(implementation.operation.GetExtend(), []byte{1}) {
		test.Fatalf("朋友圈操作未传递：%v %v", operated, err)
	}
	synced, err := client.Sync(ctx, []byte{1})
	if err != nil || !synced.GetHasMore() || !reflect.DeepEqual(implementation.key, []byte{1}) {
		test.Fatalf("朋友圈同步未传递：%v %v", synced, err)
	}
	if result, err := client.Delete(ctx, 10); err != nil || result.GetCount() != 1 || implementation.id != 10 {
		test.Fatalf("朋友圈删除未传递：%v %v", result, err)
	}
	if result, err := client.SetPrivacy(ctx, 11, true); err != nil || result.GetCount() != 1 || implementation.id != 11 || !implementation.public {
		test.Fatalf("朋友圈隐私设置未传递：%v %v", result, err)
	}
	if len(implementation.calls) != 9 {
		test.Fatalf("朋友圈业务方法未全部调用：%v", implementation.calls)
	}
}

// TestMomentsClientContext 验证全部朋友圈入口拒绝空上下文和空参数
func TestMomentsClientContext(test *testing.T) {
	client := &Client{}
	operations := []func() error{
		func() error { _, err := client.Timeline(nil, &momentstype.TimelineParams{}); return err },
		func() error { _, err := client.UserPage(nil, &momentstype.UserPageParams{}); return err },
		func() error { _, err := client.Detail(nil, 1); return err },
		func() error { _, err := client.Post(nil, &momentstype.PostParams{}); return err },
		func() error { _, err := client.Comment(nil, &momentstype.CommentParams{}); return err },
		func() error { _, err := client.Operate(nil, nil); return err },
		func() error { _, err := client.Sync(nil, nil); return err },
		func() error { _, err := client.Delete(nil, 1); return err },
		func() error { _, err := client.SetPrivacy(nil, 1, false); return err },
	}
	for _, call := range operations {
		if err := call(); err == nil {
			test.Fatal("朋友圈入口必须拒绝空上下文")
		}
	}
	checks := []func() error{
		func() error { _, err := client.Timeline(context.Background(), nil); return err },
		func() error { _, err := client.UserPage(context.Background(), nil); return err },
		func() error { _, err := client.Post(context.Background(), nil); return err },
		func() error { _, err := client.Comment(context.Background(), nil); return err },
		func() error {
			_, err := client.Operate(context.Background(), []*momentstype.Operation{nil})
			return err
		},
	}
	for _, call := range checks {
		if err := call(); status.Code(err) != codes.InvalidArgument {
			test.Fatalf("空参数应返回 InvalidArgument：%v", err)
		}
	}
}

// TestMomentsMissingResult 验证下游空结果不会冒充成功
func TestMomentsMissingResult(test *testing.T) {
	client := connectMomentsService(test, &momentsImplementation{missing: true})
	if _, err := client.Timeline(context.Background(), &momentstype.TimelineParams{}); status.Code(err) != codes.Internal {
		test.Fatalf("空时间线结果应返回 Internal：%v", err)
	}
}
